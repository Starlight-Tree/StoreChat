package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
)

// Totals は、アプリの DB の、件数と合計を出す（配りの確認と、手元の確認に使う）。
// NewSystemTotals で作ると、システムの DB の表（システムの名前のスキーマ）を数える。
type Totals struct {
	pool     *pgxpool.Pool
	bySystem bool
}

var _ warehouse.StoreTotals = (*Totals)(nil)

// NewTotals は、pool の DB を数える。
func NewTotals(pool *pgxpool.Pool) *Totals { return &Totals{pool: pool} }

// NewSystemTotals は、pool の、システムの DB（docs/adr/0047-source-databases-cdc.md）の表を数える。
func NewSystemTotals(pool *pgxpool.Pool) *Totals { return &Totals{pool: pool, bySystem: true} }

// Totals は、表のその月の行（一覧の表は、全部の行）の件数と、決めた列の合計を返す。
func (t *Totals) Totals(ctx context.Context, table warehouse.Table, month warehouse.Month) (warehouse.Manifest, error) {
	to, ok := targets[table.Name]
	if !ok {
		return warehouse.Manifest{}, fmt.Errorf("知らない表です: %q", table.Name)
	}
	name := qualified(table, t.bySystem)
	if to.date == "" {
		return t.count(ctx, name, table.Sums())
	}
	from := name + " WHERE " + to.date + " >= $1 AND " + to.date + " < $2"
	return t.count(ctx, from, table.Sums(), month.Start(), month.End())
}

// AggregateTotals は、集計の表のその月の行の件数と、足し算できる列の合計を返す。
func (t *Totals) AggregateTotals(ctx context.Context, aggregate warehouse.Aggregate, month warehouse.Month) (warehouse.Manifest, error) {
	if _, ok := directQueries[aggregate.Name]; !ok {
		return warehouse.Manifest{}, fmt.Errorf("知らない集計です: %q", aggregate.Name)
	}
	return t.count(ctx, aggregate.Name+" WHERE year_month = $1", aggregate.Sums(), month.Start())
}

// count は、from（表と条件）の件数と、columns の合計を出す。表と列の名前は、固定の一覧のものだけ（利用者の入力は入らない）。
func (t *Totals) count(ctx context.Context, from string, columns []string, args ...any) (warehouse.Manifest, error) {
	selects := []string{"count(*)"}
	for _, column := range columns {
		selects = append(selects, "coalesce(sum("+column+"), 0)::bigint")
	}
	values := make([]int64, len(selects))
	destinations := make([]any, len(selects))
	for i := range values {
		destinations[i] = &values[i]
	}
	if err := t.pool.QueryRow(ctx, "SELECT "+strings.Join(selects, ", ")+" FROM "+from, args...).Scan(destinations...); err != nil {
		return warehouse.Manifest{}, err
	}
	totals := warehouse.Manifest{Rows: values[0]}
	for i, column := range columns {
		if totals.Sums == nil {
			totals.Sums = map[string]int64{}
		}
		totals.Sums[column] = values[i+1]
	}
	return totals, nil
}
