// Package postgres は、アプリの DB（PostgreSQL）を読み書きする。型と規則は、親の warehouse にある。
package postgres

import (
	"context"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
)

// Source は、DB の表のデータがある期間を答える（verify の仕事を作る）。直接集計の読み出しにも使う。
// NewSystemSource で作ると、システムの DB の表（システムの名前のスキーマ）の期間を答える。
type Source struct {
	pool     *pgxpool.Pool
	bySystem bool
}

// NewSource は、pool の DB を読む。
func NewSource(pool *pgxpool.Pool) *Source { return &Source{pool: pool} }

// NewSystemSource は、pool の、システムの DB の表の期間を答える。
func NewSystemSource(pool *pgxpool.Pool) *Source { return &Source{pool: pool, bySystem: true} }

// qualified は、SQL に入れる表の名前。システムの DB では、システムの名前のスキーマを付ける。
func qualified(table warehouse.Table, bySystem bool) string {
	if bySystem {
		return string(table.System) + "." + table.Name
	}
	return table.Name
}

// copyTo は、COPY の結果（CSV）を w に書き、行数を返す。
func (s *Source) copyTo(ctx context.Context, query string, w io.Writer) (int64, error) {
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
