package seed

// レジ・在庫・会員のシステムの代わりに、生成したデータを、元の DB に入れる（docs/adr/0047-source-databases-cdc.md）。

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
)

// sourceShape は、元の DB の表の形。列の名前と順は、sourceTables と同じ。
type sourceShape struct {
	definitions string   // CREATE TABLE の列の定義
	key         []string // 主キー。変更を写すのに要る
}

// ほかのシステムの表は指さない（システムごとに別の持ち物のため、外部キーは付けない）。
var sourceShapes = map[string]sourceShape{
	"sales_daily": {"day_date date NOT NULL, store_id smallint NOT NULL, product_id integer NOT NULL, " +
		"units integer NOT NULL, price integer NOT NULL, sales_amount integer NOT NULL, on_promotion boolean NOT NULL",
		[]string{"day_date", "store_id", "product_id"}},
	"hourly_sales": {"day_date date NOT NULL, store_id smallint NOT NULL, hour smallint NOT NULL, sales_amount integer NOT NULL",
		[]string{"day_date", "store_id", "hour"}},
	"store_daily": {"day_date date NOT NULL, store_id smallint NOT NULL, customers integer NOT NULL",
		[]string{"day_date", "store_id"}},
	"stores": {"store_id smallint NOT NULL, store_name text NOT NULL, region_id smallint NOT NULL, location_type text NOT NULL",
		[]string{"store_id"}},
	"products": {"product_id integer NOT NULL, product_name text NOT NULL, category_id smallint NOT NULL, base_price integer NOT NULL",
		[]string{"product_id"}},
	"categories": {"category_id smallint NOT NULL, category_name text NOT NULL", []string{"category_id"}},
	"regions":    {"region_id smallint NOT NULL, region_name text NOT NULL", []string{"region_id"}},
	"inventory_daily": {"day_date date NOT NULL, store_id smallint NOT NULL, product_id integer NOT NULL, " +
		"stock_end integer NOT NULL, received integer NOT NULL, stocked_out boolean NOT NULL",
		[]string{"day_date", "store_id", "product_id"}},
	"delivery_schedules": {"store_id smallint NOT NULL, category_id smallint NOT NULL, day_of_week smallint NOT NULL",
		[]string{"store_id", "category_id", "day_of_week"}},
	// 発注（day_date が発注日）と、商品ごとの入荷までの日数（docs/adr/0066-order-lead-time.md）
	"purchase_orders": {"day_date date NOT NULL, store_id smallint NOT NULL, product_id integer NOT NULL, " +
		"arrives_on date NOT NULL, units integer NOT NULL",
		[]string{"store_id", "product_id", "arrives_on"}},
	"lead_times": {"product_id integer NOT NULL, lead_days smallint NOT NULL", []string{"product_id"}},
	// 行事の日と、行事の時期だけ扱う商品（docs/adr/0079-event-order-deadline.md）
	"event_dates": {"event_id smallint NOT NULL, event_date date NOT NULL, event_name text NOT NULL", []string{"event_id", "event_date"}},
	"event_products": {"product_id integer NOT NULL, event_id smallint NOT NULL, sells_before smallint NOT NULL, sells_after smallint NOT NULL",
		[]string{"product_id"}},
	"member_visits": {"visit_id integer NOT NULL, member_id integer NOT NULL, day_date date NOT NULL, " +
		"store_id smallint NOT NULL, amount integer NOT NULL",
		[]string{"visit_id"}},
	"members": {"member_id integer NOT NULL, registered_on date NOT NULL", []string{"member_id"}},
	"weather_daily": {"day_date date NOT NULL, region_id smallint NOT NULL, mean_temp_tenths smallint NOT NULL, normal_temp_tenths smallint NOT NULL",
		[]string{"day_date", "region_id"}},
}

// WriteDatabase は、systems の表を、システムの名前のスキーマに作り、data の中身にそろえる。
// 同じ行は書き換えない（変更を写すサービスに、要らない変更を流さないため）。表ごとに 1 つのトランザクションにする。
func WriteDatabase(ctx context.Context, pool *pgxpool.Pool, data *Dataset, systems []warehouse.System) error {
	for _, table := range sourceTables(data) {
		meta, err := warehouse.ParseTable(table.name)
		if err != nil {
			return err
		}
		if !slices.Contains(systems, meta.System) {
			continue
		}
		if err := writeSourceTable(ctx, pool, string(meta.System), table); err != nil {
			return fmt.Errorf("%s.%s を入れられません: %w", meta.System, table.name, err)
		}
	}
	return nil
}

// writeSourceTable は、行をいったん一時的な表に入れ、違う所だけを、消す・直す・足す。
// 表と列の名前は、このファイルと sourceTables の固定の一覧のものだけ（利用者の入力は入らない）。
func writeSourceTable(ctx context.Context, pool *pgxpool.Pool, schema string, table sourceTable) error {
	shape, ok := sourceShapes[table.name]
	if !ok {
		return fmt.Errorf("知らない表です: %q", table.name)
	}
	content, err := rowsAsCSV(table)
	if err != nil {
		return err
	}

	name := schema + "." + table.name
	columns := strings.Join(table.columns, ", ")
	var sameKey, set, current, incoming []string
	for _, column := range table.columns {
		if slices.Contains(shape.key, column) {
			sameKey = append(sameKey, "t."+column+" = i."+column)
			continue
		}
		set = append(set, column+" = i."+column)
		current = append(current, "t."+column)
		incoming = append(incoming, "i."+column)
	}
	match := strings.Join(sameKey, " AND ")

	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, statement := range []string{
			"CREATE SCHEMA IF NOT EXISTS " + schema,
			"CREATE TABLE IF NOT EXISTS " + name + " (" + shape.definitions + ", PRIMARY KEY (" + strings.Join(shape.key, ", ") + "))",
			"CREATE TEMPORARY TABLE incoming (LIKE " + name + ") ON COMMIT DROP",
		} {
			if _, err := tx.Exec(ctx, statement); err != nil {
				return err
			}
		}
		if _, err := tx.Conn().PgConn().CopyFrom(ctx, content, "COPY incoming ("+columns+") FROM STDIN (FORMAT csv)"); err != nil {
			return err
		}
		statements := []string{
			"ANALYZE incoming",
			"DELETE FROM " + name + " AS t WHERE NOT EXISTS (SELECT 1 FROM incoming AS i WHERE " + match + ")",
		}
		// 主キーだけの表（入庫の予定）には、直す列がない
		if len(set) > 0 {
			statements = append(statements, "UPDATE "+name+" AS t SET "+strings.Join(set, ", ")+" FROM incoming AS i WHERE "+match+
				" AND ("+strings.Join(current, ", ")+") IS DISTINCT FROM ("+strings.Join(incoming, ", ")+")")
		}
		statements = append(statements, "INSERT INTO "+name+" ("+columns+") SELECT "+columns+" FROM incoming AS i WHERE NOT EXISTS (SELECT 1 FROM "+
			name+" AS t WHERE "+match+")")
		for _, statement := range statements {
			if _, err := tx.Exec(ctx, statement); err != nil {
				return err
			}
		}
		return nil
	})
}

// rowsAsCSV は、表の行を、見出しなしの CSV にする。
func rowsAsCSV(table sourceTable) (*bytes.Buffer, error) {
	var content bytes.Buffer
	writer := csv.NewWriter(&content)
	for i := range table.count {
		if err := writer.Write(table.row(i)); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	return &content, writer.Error()
}
