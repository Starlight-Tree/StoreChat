package postgres

import (
	"context"
	"fmt"
	"io"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
)

// Aggregates は、DB の集計テーブル（画面が読む）を、月の単位で置き換える。
type Aggregates struct{ pool *pgxpool.Pool }

var _ warehouse.AggregateWriter = (*Aggregates)(nil)

// NewAggregates は、pool の DB の集計テーブルを置き換える。
func NewAggregates(pool *pgxpool.Pool) *Aggregates { return &Aggregates{pool: pool} }

// ReplaceAggregate は、集計テーブルのその月の行を消してから、csv（集計テーブルの列の順。見出しなし）の行を入れ、入れた行数を返す。
// 1 つのトランザクションで行う。途中で失敗したら、その月は前のまま。ほかの月の行には触れない。
// csv に別の月の行が混ざっているときも、失敗にする。
func (a *Aggregates) ReplaceAggregate(ctx context.Context, aggregate warehouse.Aggregate, month warehouse.Month, csv io.Reader) (int64, error) {
	if _, ok := directQueries[aggregate.Name]; !ok {
		return 0, fmt.Errorf("知らない集計です: %q", aggregate.Name)
	}
	var rows int64
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		// 表名を SQL に入れるのは、上で確かめた、知っている集計の名前だけ。利用者の入力は入らない。
		var err error
		rows, err = replaceMonthRows(ctx, tx, aggregate.Name+" WHERE year_month = $1", []any{month.Start()},
			"COPY "+aggregate.Name+" FROM STDIN WITH (FORMAT csv)", month, csv)
		return err
	})
	if err != nil {
		return 0, err
	}
	return rows, nil
}
