// Package postgres は、売上・在庫・顧客の集計を PostgreSQL で行う。SQL は先に用意したものだけを実行する（docs/adr/0003-database.md）。
// 問いと結果の型、期間と比べ方の規則は、親の analytics にある。
package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

// 切り口ごとの SQL の部品。SQL の文に入るのは、ここに書いたものだけ。
// 選べる切り口（domain の analytics）は、全部ここに書く
var dimensionSQL = map[analytics.Dimension]struct{ group, order string }{
	analytics.Month:    {group: "year_month", order: "year_month"},
	analytics.Store:    {group: "store_id, store_name", order: "store_id"},
	analytics.Hour:     {group: "hour", order: "hour"},
	analytics.Region:   {group: "region_id, region_name", order: "region_id"},
	analytics.Category: {group: "category_id, category_name", order: "category_id"},
	analytics.Product:  {group: "product_id, product_name", order: "product_id"},
}

// Sales は、売上を集計する。
type Sales struct {
	pool    *pgxpool.Pool
	maxRows int
}

// NewSales は、pool の売上を集計する。
func NewSales(pool *pgxpool.Pool) *Sales { return &Sales{pool: pool, maxRows: analytics.MaxRows} }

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

// UpdatedOn は、データを作った日を返す。記録がなければ、ゼロの時刻。
func (s *Sales) UpdatedOn(ctx context.Context) (time.Time, error) {
	var value string
	err := s.pool.QueryRow(ctx, "SELECT info_value FROM dataset_info WHERE info_key = 'generated_on'").Scan(&value)
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("データの更新日を調べられません: %w", err)
	}
	day, err := time.Parse(time.DateOnly, value)
	if err != nil {
		return time.Time{}, fmt.Errorf("データの更新日の形が違います: %w", err)
	}
	return day, nil
}

// Total は、売上額を切り口ごとに合計する。行は、切り口の順に昇順で並ぶ。
func (s *Sales) Total(ctx context.Context, query analytics.Query) (analytics.Result, error) {
	if err := query.Validate(); err != nil {
		return analytics.Result{}, err
	}
	result := analytics.Result{GroupBy: slices.Clone(query.GroupBy), Compare: query.Compare}
	var err error
	if result.Filter, err = s.filter(ctx, query.ProductIDs); err != nil {
		return analytics.Result{}, err
	}
	if query.From != nil {
		if result.From, result.To, err = s.cut(ctx, *query.From, *query.To); err != nil {
			return analytics.Result{}, err
		}
	} else {
		_, last, err := s.DataPeriod(ctx)
		if err != nil {
			return analytics.Result{}, err
		}
		// 期間を省くと、データの最終日の月までの 3 か月。比べるときは、最終日の月だけ
		months := 3
		if query.Compare != "" {
			months = 1
		}
		result.From, result.To = analytics.FirstOfMonth(last).AddDate(0, 1-months, 0), last
	}

	rows, err := s.sum(ctx, query, result.From, result.To)
	if err != nil {
		return analytics.Result{}, err
	}
	result.Rows = rows
	if query.Compare != "" {
		result.CompareFrom, result.CompareTo = analytics.PeriodMonthsAgo(result.From, result.To, query.Compare.MonthsBefore())
		before, err := s.sum(ctx, query, result.CompareFrom, result.CompareTo)
		if err != nil {
			return analytics.Result{}, err
		}
		analytics.AddComparison(result.Rows, before)
	}
	return result, nil
}

// cut は、期間を、データがある範囲に切り詰める。データのない日まで「集計した期間」として根拠に出さないため。
// まったく重ならないときは、そのまま返す（結果は 0 行になる）。
func (s *Sales) cut(ctx context.Context, from, to time.Time) (time.Time, time.Time, error) {
	first, last, err := s.DataPeriod(ctx)
	if err != nil {
		return from, to, err
	}
	if to.Before(first) || from.After(last) {
		return from, to, nil
	}
	if from.Before(first) {
		from = first
	}
	if to.After(last) {
		to = last
	}
	return from, to, nil
}

// filter は、絞る商品の名前を読む。絞らなければ nil。ない商品の番号があれば、指定の誤り。
func (s *Sales) filter(ctx context.Context, ids []int) (*analytics.ProductFilter, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.pool.Query(ctx,
		"SELECT 'product' AS kind, product_id::int, product_name FROM products WHERE product_id = ANY($1) ORDER BY product_id", ids)
	if err != nil {
		return nil, fmt.Errorf("絞る商品を読めません: %w", err)
	}
	products, err := pgx.CollectRows(rows, pgx.RowToStructByPos[analytics.Entity])
	if err != nil {
		return nil, fmt.Errorf("絞る商品を読めません: %w", err)
	}
	if len(products) != len(ids) {
		return nil, fmt.Errorf("%w: ない商品の番号があります", analytics.ErrInvalidQuery)
	}
	return &analytics.ProductFilter{Products: products}, nil
}

// sum は、from から to まで（両端を含む）の売上額を、query の切り口ごとに合計する。
func (s *Sales) sum(ctx context.Context, query analytics.Query, from, to time.Time) ([]analytics.Row, error) {
	groupBy := query.GroupBy
	var groups, orders []string
	for _, dimension := range groupBy {
		groups = append(groups, dimensionSQL[dimension].group)
		orders = append(orders, dimensionSQL[dimension].order)
	}
	view := "v_sales"
	if slices.Contains(groupBy, analytics.Hour) {
		view = "v_hourly_sales"
	}
	where, args := "day_date BETWEEN $1 AND $2 AND ($3::int IS NULL OR store_id = $3)", []any{from, to, access.StoreID(ctx)}
	if len(query.ProductIDs) > 0 { // 時間帯別の view には、商品の列がない
		where, args = where+" AND product_id = ANY($4)", append(args, query.ProductIDs)
	}
	// 値（期間・店舗・商品）は $1〜$4 で渡す。文字をつなぐのは、固定の部品と、上限の数だけ。
	// 上限より 1 行多く読み、読めたら多すぎると見なして、そこで打ち切る
	sql := fmt.Sprintf(
		"SELECT %s, sum(sales_amount)::bigint AS sales_amount FROM %s "+
			"WHERE %s GROUP BY %s ORDER BY %s LIMIT %d",
		strings.Join(groups, ", "), view, where, strings.Join(groups, ", "), strings.Join(orders, ", "), s.maxRows+1)

	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("売上を集計できません: %w", err)
	}
	defer rows.Close()
	found := []analytics.Row{}
	for rows.Next() {
		row, err := scanRow(rows, groupBy)
		if err != nil {
			return nil, fmt.Errorf("集計の結果を読めません: %w", err)
		}
		found = append(found, row)
		if len(found) > s.maxRows {
			return nil, analytics.ErrTooManyRows
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("売上を集計できません: %w", err)
	}
	return found, nil
}

func scanRow(rows pgx.Rows, groupBy []analytics.Dimension) (analytics.Row, error) {
	var row analytics.Row
	var month time.Time
	var targets []any
	for _, dimension := range groupBy {
		switch dimension {
		case analytics.Month:
			targets = append(targets, &month)
		case analytics.Store:
			targets = append(targets, &row.StoreID, &row.StoreName)
		case analytics.Hour:
			targets = append(targets, &row.Hour)
		case analytics.Region:
			targets = append(targets, &row.RegionID, &row.RegionName)
		case analytics.Category:
			targets = append(targets, &row.CategoryID, &row.CategoryName)
		case analytics.Product:
			targets = append(targets, &row.ProductID, &row.ProductName)
		}
	}
	if err := rows.Scan(append(targets, &row.SalesAmount)...); err != nil {
		return analytics.Row{}, err
	}
	if !month.IsZero() {
		row.Month = month.Format("2006-01")
	}
	return row, nil
}
