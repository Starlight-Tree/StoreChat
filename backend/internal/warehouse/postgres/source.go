// Package postgres は、アプリの DB（PostgreSQL）を読み書きする。型と規則は、親の warehouse にある。
package postgres

import (
	"context"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Source は、DB の表のデータがある期間を答える（verify の仕事を作る）。直接集計の読み出しにも使う。
type Source struct{ pool *pgxpool.Pool }

// NewSource は、pool の DB を読む。
func NewSource(pool *pgxpool.Pool) *Source { return &Source{pool: pool} }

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
