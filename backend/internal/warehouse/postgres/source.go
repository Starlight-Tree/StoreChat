// Package postgres は、アプリの DB（PostgreSQL）を読み書きする。型と規則は、親の warehouse にある。
package postgres

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
)

// Source は、DB の表のデータがある期間を答える（verify の仕事を作る）。直接集計の読み出しにも使う。
// NewSystemSource で作ると、システムの DB の表（システムの名前のスキーマ）の期間を答え、行を読む。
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

var _ warehouse.Source = (*Source)(nil)

// ReadMonth は、表のその月の行を、配る列の順の、見出しなしの CSV にして w に書き、行数を返す。
func (s *Source) ReadMonth(ctx context.Context, table warehouse.Table, month warehouse.Month, w io.Writer) (int64, error) {
	to, ok := targets[table.Name]
	if !ok || to.date == "" {
		return 0, fmt.Errorf("月ごとに読めない表です: %q", table.Name)
	}
	// COPY は値を後から渡せないので、日付は文に入れる。表と列の名前は固定の一覧、日付は Month から作るもので、利用者の入力は入らない
	where := fmt.Sprintf(" WHERE %[1]s >= '%[2]s' AND %[1]s < '%[3]s'", to.date, month.Start().Format(time.DateOnly), month.End().Format(time.DateOnly))
	return s.copyTo(ctx, s.selectCSV(table, to.columns, where), w)
}

// ReadAll は、一覧の表の全部の行を、同じ形の CSV にして w に書き、行数を返す。
func (s *Source) ReadAll(ctx context.Context, table warehouse.Table, w io.Writer) (int64, error) {
	to, ok := targets[table.Name]
	if !ok || to.date != "" {
		return 0, fmt.Errorf("丸ごと読めない表です: %q", table.Name)
	}
	return s.copyTo(ctx, s.selectCSV(table, to.columns, ""), w)
}

// selectCSV は、columns を CSV で出す COPY の文。
func (s *Source) selectCSV(table warehouse.Table, columns []string, where string) string {
	return "COPY (SELECT " + strings.Join(columns, ", ") + " FROM " + qualified(table, s.bySystem) + where + ") TO STDOUT WITH (FORMAT csv)"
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
