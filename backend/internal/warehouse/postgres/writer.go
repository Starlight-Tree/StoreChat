package postgres

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
)

// target は、配る先の表。列は、CSV の列の順（BigQuery の表と同じ）。表名と列名を SQL に入れるのは、下の表に載っているものだけ。
type target struct {
	columns []string
	date    string // 月で区切る日付の列。一覧の表は空
	id      string // 番号の列（一覧の表は、これで上書きする。自動の採番があれば、合わせ直す）
	replace bool   // 番号がなく、ほかの表から指されない一覧は、配られた分で丸ごと入れ替える
}

var targets = map[string]target{
	"sales_daily":        {columns: []string{"day_date", "store_id", "product_id", "units", "price", "sales_amount", "on_promotion"}, date: "day_date"},
	"inventory_daily":    {columns: []string{"day_date", "store_id", "product_id", "stock_end", "received", "stocked_out"}, date: "day_date"},
	"store_daily":        {columns: []string{"day_date", "store_id", "customers"}, date: "day_date"},
	"hourly_sales":       {columns: []string{"day_date", "store_id", "hour", "sales_amount"}, date: "day_date"},
	"member_visits":      {columns: []string{"visit_id", "member_id", "day_date", "store_id", "amount"}, date: "day_date", id: "visit_id"},
	"regions":            {columns: []string{"region_id", "region_name"}, id: "region_id"},
	"stores":             {columns: []string{"store_id", "store_name", "region_id", "location_type"}, id: "store_id"},
	"categories":         {columns: []string{"category_id", "category_name"}, id: "category_id"},
	"products":           {columns: []string{"product_id", "product_name", "category_id", "base_price"}, id: "product_id"},
	"members":            {columns: []string{"member_id", "registered_on"}, id: "member_id"},
	"delivery_schedules": {columns: []string{"store_id", "category_id", "day_of_week"}, replace: true},
	"purchase_orders":    {columns: []string{"day_date", "store_id", "product_id", "arrives_on", "units"}, date: "day_date"},
	"lead_times":         {columns: []string{"product_id", "lead_days"}, replace: true},
	"event_dates":        {columns: []string{"event_id", "event_date", "event_name"}, replace: true},
	"event_products":     {columns: []string{"product_id", "event_id", "sells_before", "sells_after"}, replace: true},
	"weather_daily":      {columns: []string{"day_date", "region_id", "mean_temp_tenths", "normal_temp_tenths"}, date: "day_date"},
}

// Writer は、配られた明細と一覧を、アプリの DB に入れる（docs/adr/0046-source-systems.md）。
type Writer struct{ pool *pgxpool.Pool }

var _ warehouse.Destination = (*Writer)(nil)

// NewWriter は、pool の DB に入れる。
func NewWriter(pool *pgxpool.Pool) *Writer { return &Writer{pool: pool} }

// ReplaceMonth は、日次の表のその月の行を消してから、csv（見出しなし）の行を入れ、入れた行数を返す。
// 1 つのトランザクションで行う。途中で失敗したら、その月は前のまま。csv に別の月の行が混ざっているときも、失敗にする。
func (w *Writer) ReplaceMonth(ctx context.Context, table warehouse.Table, month warehouse.Month, csv io.Reader) (int64, error) {
	to, ok := targets[table.Name]
	if !ok || to.date == "" {
		return 0, fmt.Errorf("月ごとに入れられない表です: %q", table.Name)
	}
	var rows int64
	err := pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		inMonth := table.Name + " WHERE " + to.date + " >= $1 AND " + to.date + " < $2"
		var err error
		rows, err = replaceMonthRows(ctx, tx, inMonth, []any{month.Start(), month.End()}, copyFrom(table.Name, to.columns), month, csv)
		if err != nil {
			return err
		}
		return alignSequence(ctx, tx, table.Name, to)
	})
	if err != nil {
		return 0, err
	}
	return rows, nil
}

// replaceMonthRows は、inMonth（「表 WHERE その月の条件」。引数は args）の行を消してから、copySQL で csv を入れ、入れた行数を返す。
// csv に別の月の行が混ざっているときは、失敗にする。inMonth と copySQL は、呼ぶ側で確かめた表の名前から作る。
func replaceMonthRows(ctx context.Context, tx pgx.Tx, inMonth string, args []any, copySQL string, month warehouse.Month, csv io.Reader) (int64, error) {
	if _, err := tx.Exec(ctx, "DELETE FROM "+inMonth, args...); err != nil {
		return 0, fmt.Errorf("その月の行を消せません: %w", err)
	}
	tag, err := tx.Conn().PgConn().CopyFrom(ctx, csv, copySQL)
	if err != nil {
		return 0, fmt.Errorf("行を入れられません: %w", err)
	}
	var stored int64
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+inMonth, args...).Scan(&stored); err != nil {
		return 0, err
	}
	if stored != tag.RowsAffected() {
		return 0, fmt.Errorf("別の月の行が混ざっています（入れた %d 行のうち、%s の行は %d 行）", tag.RowsAffected(), month, stored)
	}
	return tag.RowsAffected(), nil
}

// ReplaceAll は、一覧の表を、番号で上書きし、csv の行数を返す。行は消さない（売上や予測から指されているため）。
// csv に無い番号の行は、そのまま残る。番号がない一覧（入庫の予定など。ほかの表から指されない）は、配られた分で丸ごと入れ替える。
func (w *Writer) ReplaceAll(ctx context.Context, table warehouse.Table, csv io.Reader) (int64, error) {
	to, ok := targets[table.Name]
	if !ok || to.date != "" {
		return 0, fmt.Errorf("丸ごと入れられない表です: %q", table.Name)
	}
	var rows int64
	err := pgx.BeginFunc(ctx, w.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "CREATE TEMP TABLE delivered_list (LIKE "+table.Name+") ON COMMIT DROP"); err != nil {
			return err
		}
		tag, err := tx.Conn().PgConn().CopyFrom(ctx, csv, copyFrom("delivered_list", to.columns))
		if err != nil {
			return fmt.Errorf("行を入れられません: %w", err)
		}
		rows = tag.RowsAffected()

		if to.replace {
			if _, err := tx.Exec(ctx, "DELETE FROM "+table.Name); err != nil {
				return fmt.Errorf("前の行を消せません: %w", err)
			}
			columns := strings.Join(to.columns, ", ")
			if _, err := tx.Exec(ctx, fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM delivered_list", table.Name, columns, columns)); err != nil {
				return fmt.Errorf("行を入れられません: %w", err)
			}
			return nil
		}
		var updates []string
		for _, column := range to.columns {
			if column != to.id {
				updates = append(updates, column+" = EXCLUDED."+column)
			}
		}
		columns := strings.Join(to.columns, ", ")
		upsert := fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM delivered_list ON CONFLICT (%s) DO UPDATE SET %s",
			table.Name, columns, columns, to.id, strings.Join(updates, ", "))
		if _, err := tx.Exec(ctx, upsert); err != nil {
			return fmt.Errorf("行を上書きできません: %w", err)
		}
		return alignSequence(ctx, tx, table.Name, to)
	})
	if err != nil {
		return 0, err
	}
	return rows, nil
}

// RecordGeneratedOn は、データの情報（dataset_info）の「データを作った日」を、day にする。
func (w *Writer) RecordGeneratedOn(ctx context.Context, day time.Time) error {
	_, err := w.pool.Exec(ctx, `INSERT INTO dataset_info (info_key, info_value) VALUES ('generated_on', $1)
		ON CONFLICT (info_key) DO UPDATE SET info_value = EXCLUDED.info_value`, day.Format(time.DateOnly))
	if err != nil {
		return fmt.Errorf("データを作った日を書けません: %w", err)
	}
	return nil
}

// AdvanceGeneratedOn は、データの最後の日が「データを作った日」に追いついていれば、day にする（毎日、続きの日が足されるとき）。
// 作った日が、データの最後の日より前のまま残らないようにする。
func (w *Writer) AdvanceGeneratedOn(ctx context.Context, day time.Time) error {
	_, err := w.pool.Exec(ctx, `UPDATE dataset_info SET info_value = $1
		WHERE info_key = 'generated_on' AND info_value::date <= (SELECT max(day_date) FROM sales_daily)`, day.Format(time.DateOnly))
	if err != nil {
		return fmt.Errorf("データを作った日を書けません: %w", err)
	}
	return nil
}

func copyFrom(table string, columns []string) string {
	return "COPY " + table + " (" + strings.Join(columns, ", ") + ") FROM STDIN WITH (FORMAT csv)"
}

// alignSequence は、番号を指定して入れた後、次の自動の採番を、いちばん大きい番号の次に合わせる。
func alignSequence(ctx context.Context, tx pgx.Tx, table string, to target) error {
	if to.id == "" {
		return nil
	}
	// 表と列の名前は、上の固定の一覧だけ
	query := fmt.Sprintf("SELECT setval(pg_get_serial_sequence('%s', '%s'), (SELECT max(%s) FROM %s))", table, to.id, to.id, table)
	if _, err := tx.Exec(ctx, query); err != nil {
		return fmt.Errorf("%s の採番: %w", table, err)
	}
	return nil
}
