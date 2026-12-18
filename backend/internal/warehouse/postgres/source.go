// Package postgres は、写す元の DB（PostgreSQL）から、表の 1 か月分を CSV にして読む。型と規則は、親の warehouse にある。
package postgres

import (
	"context"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
)

// shape は、写す表の読み方。表名を SQL に入れるのは、下の表に載っているものだけ。
type shape struct {
	columns    string // CSV の列（順も）。BigQuery の表の列と同じ順にする
	dateColumn string // 月で区切る日付の列
	order      string // 並び。同じ月は、いつ読んでも同じ CSV になるようにする
}

var shapes = map[string]shape{
	"sales_daily": {
		columns:    "to_char(day_date, 'YYYY-MM-DD'), store_id, product_id, units, price, sales_amount, on_promotion::text",
		dateColumn: "day_date",
		order:      "day_date, store_id, product_id",
	},
	"inventory_daily": {
		columns:    "to_char(day_date, 'YYYY-MM-DD'), store_id, product_id, stock_end, received, stocked_out::text",
		dateColumn: "day_date",
		order:      "day_date, store_id, product_id",
	},
	"store_daily": {
		columns:    "to_char(day_date, 'YYYY-MM-DD'), store_id, customers",
		dateColumn: "day_date",
		order:      "day_date, store_id",
	},
	"hourly_sales": {
		columns:    "to_char(day_date, 'YYYY-MM-DD'), store_id, hour, sales_amount",
		dateColumn: "day_date",
		order:      "day_date, store_id, hour",
	},
	"member_visits": {
		columns:    "visit_id, member_id, to_char(day_date, 'YYYY-MM-DD'), store_id, amount",
		dateColumn: "day_date",
		order:      "day_date, store_id, visit_id",
	},
}

// Source は、DB から 1 か月分を読む。
type Source struct{ pool *pgxpool.Pool }

var _ warehouse.Source = (*Source)(nil)

// NewSource は、pool の DB から読む。
func NewSource(pool *pgxpool.Pool) *Source { return &Source{pool: pool} }

// ReadMonth は、表のその月の行を、見出しなしの CSV にして w に書き、行数を返す。
// 月の最初の日から、次の月の最初の日の前日までを読む。行がない月は、0 行で成功にする。
func (s *Source) ReadMonth(ctx context.Context, table warehouse.Table, month warehouse.Month, w io.Writer) (int64, error) {
	shape, ok := shapes[table.Name]
	if !ok {
		return 0, fmt.Errorf("写せない表です: %q", table.Name)
	}
	const date = "2006-01-02"
	// COPY には値を渡せない。表名と列名は上の表から、日付は time から作るので、利用者の入力は入らない。
	query := fmt.Sprintf(
		"COPY (SELECT %s FROM %s WHERE %s >= '%s' AND %s < '%s' ORDER BY %s) TO STDOUT WITH (FORMAT csv)",
		shape.columns, table.Name,
		shape.dateColumn, month.Start().Format(date),
		shape.dateColumn, month.End().Format(date),
		shape.order,
	)

	conn, err := s.pool.Acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Release()
	tag, err := conn.Conn().PgConn().CopyTo(ctx, w, query)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
