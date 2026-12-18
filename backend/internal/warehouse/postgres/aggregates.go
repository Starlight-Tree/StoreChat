package postgres

import (
	"context"
	"fmt"
	"io"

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
	tx, err := a.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }() // Commit のあとは、何もしない

	// 表名を SQL に入れるのは、上で確かめた、知っている集計の名前だけ。利用者の入力は入らない。
	if _, err := tx.Exec(ctx, "DELETE FROM "+aggregate.Name+" WHERE year_month = $1", month.Start()); err != nil {
		return 0, fmt.Errorf("その月の行を消せません: %w", err)
	}
	tag, err := tx.Conn().PgConn().CopyFrom(ctx, csv, "COPY "+aggregate.Name+" FROM STDIN WITH (FORMAT csv)")
	if err != nil {
		return 0, fmt.Errorf("行を入れられません: %w", err)
	}
	var inMonth int64
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM "+aggregate.Name+" WHERE year_month = $1", month.Start()).Scan(&inMonth); err != nil {
		return 0, err
	}
	if inMonth != tag.RowsAffected() {
		return 0, fmt.Errorf("別の月の行が混ざっています（入れた %d 行のうち、%s の行は %d 行）", tag.RowsAffected(), month, inMonth)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
