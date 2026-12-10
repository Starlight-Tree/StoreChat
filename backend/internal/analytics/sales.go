// Package analytics は、集計をする。SQL は先に用意したものだけを実行する（docs/adr/0003-database.md）。
package analytics

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Dimension は、切り口。
type Dimension string

const (
	Month Dimension = "month"
	Store Dimension = "store"
)

// 切り口ごとの SQL の部品。SQL の文に入るのは、ここに書いたものだけ
var dimensions = map[Dimension]struct{ group, order string }{
	Month: {group: "year_month", order: "year_month"},
	Store: {group: "store_id, store_name", order: "store_id"},
}

// ErrInvalidQuery は、指定が仕様に合わないことを表す。
var ErrInvalidQuery = errors.New("集計の指定に誤りがあります")

// Query は、売上の集計の指定。From と To は、両方指定するか、両方省く。To の日を含む。
type Query struct {
	GroupBy  []Dimension
	From, To *time.Time
}

// Validate は、指定が仕様に合うかを確かめる。
func (q Query) Validate() error {
	if len(q.GroupBy) == 0 {
		return fmt.Errorf("%w: 切り口がありません", ErrInvalidQuery)
	}
	for i, dimension := range q.GroupBy {
		if _, ok := dimensions[dimension]; !ok {
			return fmt.Errorf("%w: 一覧にない切り口です", ErrInvalidQuery)
		}
		if slices.Contains(q.GroupBy[:i], dimension) {
			return fmt.Errorf("%w: 同じ切り口が 2 回あります", ErrInvalidQuery)
		}
	}
	if (q.From == nil) != (q.To == nil) {
		return fmt.Errorf("%w: 期間の最初と最後は、両方指定してください", ErrInvalidQuery)
	}
	if q.From != nil && q.From.After(*q.To) {
		return fmt.Errorf("%w: 期間の最初が、最後より後です", ErrInvalidQuery)
	}
	return nil
}

// Row は、結果の 1 行。切り口に選んでいない項目は、空になる。
type Row struct {
	Month       string // 例 "2026-11"
	StoreID     int
	StoreName   string
	SalesAmount int64 // 円
}

// Result は、集計の結果と、その期間と切り口。
type Result struct {
	GroupBy  []Dimension
	From, To time.Time
	Rows     []Row
}

// Sales は、売上を集計する。
type Sales struct{ pool *pgxpool.Pool }

// NewSales は、pool の売上を集計する。
func NewSales(pool *pgxpool.Pool) *Sales { return &Sales{pool: pool} }

// DataPeriod は、データの最初の日と最後の日を返す。
func (s *Sales) DataPeriod(ctx context.Context) (first, last time.Time, err error) {
	var from, to *time.Time
	if err := s.pool.QueryRow(ctx, "SELECT min(day_date), max(day_date) FROM sales_daily").Scan(&from, &to); err != nil {
		return first, last, fmt.Errorf("データの期間を調べられません: %w", err)
	}
	if from == nil || to == nil {
		return first, last, errors.New("売上のデータがありません")
	}
	return *from, *to, nil
}

// Total は、売上額を切り口ごとに合計する。行は、切り口の順に昇順で並ぶ。
func (s *Sales) Total(ctx context.Context, query Query) (Result, error) {
	if err := query.Validate(); err != nil {
		return Result{}, err
	}
	result := Result{GroupBy: slices.Clone(query.GroupBy), Rows: []Row{}}
	if query.From != nil {
		result.From, result.To = *query.From, *query.To
	} else {
		// 期間を省くと、データの最終日の月までの 3 か月
		_, last, err := s.DataPeriod(ctx)
		if err != nil {
			return Result{}, err
		}
		result.From = time.Date(last.Year(), last.Month()-2, 1, 0, 0, 0, 0, time.UTC)
		result.To = last
	}

	var groups, orders []string
	for _, dimension := range query.GroupBy {
		groups = append(groups, dimensions[dimension].group)
		orders = append(orders, dimensions[dimension].order)
	}
	// 値（期間）は $1・$2 で渡す。文字をつなぐのは、上の固定の部品だけ
	sql := fmt.Sprintf(
		"SELECT %s, sum(sales_amount)::bigint AS sales_amount FROM v_sales WHERE day_date BETWEEN $1 AND $2 GROUP BY %s ORDER BY %s",
		strings.Join(groups, ", "), strings.Join(groups, ", "), strings.Join(orders, ", "))

	rows, err := s.pool.Query(ctx, sql, result.From, result.To)
	if err != nil {
		return Result{}, fmt.Errorf("売上を集計できません: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		row, err := scanRow(rows, query.GroupBy)
		if err != nil {
			return Result{}, fmt.Errorf("集計の結果を読めません: %w", err)
		}
		result.Rows = append(result.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return Result{}, fmt.Errorf("売上を集計できません: %w", err)
	}
	return result, nil
}

func scanRow(rows pgx.Rows, groupBy []Dimension) (Row, error) {
	var row Row
	var month time.Time
	var targets []any
	for _, dimension := range groupBy {
		switch dimension {
		case Month:
			targets = append(targets, &month)
		case Store:
			targets = append(targets, &row.StoreID, &row.StoreName)
		}
	}
	if err := rows.Scan(append(targets, &row.SalesAmount)...); err != nil {
		return Row{}, err
	}
	if !month.IsZero() {
		row.Month = month.Format("2006-01")
	}
	return row, nil
}
