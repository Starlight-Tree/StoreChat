package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"storechat/internal/analytics"
)

// ReorderPoints は、データの最後の日の在庫が発注点以下の、店舗 × 商品を、失う売上の見込みの多い順に返す（docs/adr/0053-reorder-point.md）。
// 発注点は、次の入庫の前の日までの、日ごとの 95% 点の合計（analytics.Reorder。docs/adr/0064-reorder-quantile.md）。
// 次の入庫が翌日の組は出ない。store の扱いと、出せないときは Outlook と同じ（analytics.ErrNoOutlook）。
// 95% 点のない回（マイグレーション 018 より前に作った予測）も、出せない。
func (s *Sales) ReorderPoints(ctx context.Context, store *int) (analytics.ReorderReport, error) {
	store, asOf, runID, err := s.outlookBasis(ctx, store)
	if err != nil {
		return analytics.ReorderReport{}, err
	}

	// 次の入庫の日は、Outlook と同じ。予測と 95% 点は、同じ日の並びで取る
	rows, err := s.pool.Query(ctx, `
		WITH next_delivery AS (
		  SELECT ds.store_id, ds.category_id, min(g.n)::int AS gap
		  FROM delivery_schedules ds, generate_series(1, 7) AS g(n)
		  WHERE extract(isodow FROM $2::date + g.n)::int = ds.day_of_week
		  GROUP BY ds.store_id, ds.category_id)
		SELECT i.store_id::int, st.store_name, i.product_id, p.product_name, p.base_price, i.stock_end, nd.gap,
		       coalesce(array_agg(f.predicted_units::float8 ORDER BY f.target_date) FILTER (WHERE f.target_date IS NOT NULL), '{}')::float8[],
		       coalesce(array_agg(f.upper_units::float8 ORDER BY f.target_date) FILTER (WHERE f.upper_units IS NOT NULL), '{}')::float8[],
		       coalesce(bool_or(f.target_date IS NOT NULL AND f.upper_units IS NULL), false)
		FROM inventory_daily i
		JOIN products p ON p.product_id = i.product_id
		JOIN stores st ON st.store_id = i.store_id
		JOIN next_delivery nd ON nd.store_id = i.store_id AND nd.category_id = p.category_id
		LEFT JOIN forecasts f ON f.run_id = $1 AND f.store_id = i.store_id AND f.product_id = i.product_id
		     AND f.target_date > $2::date AND f.target_date < $2::date + nd.gap
		WHERE i.day_date = $2::date AND ($3::int IS NULL OR i.store_id = $3)
		GROUP BY i.store_id, st.store_name, i.product_id, p.product_name, p.base_price, i.stock_end, nd.gap`,
		runID, asOf, store)
	if err != nil {
		return analytics.ReorderReport{}, fmt.Errorf("発注点を調べられません: %w", err)
	}
	defer rows.Close()

	report := analytics.ReorderReport{AsOf: asOf}
	var found []analytics.ReorderRow
	for rows.Next() {
		var row analytics.ReorderRow
		var price, gap int
		var daily, upper []float64
		var noUpper bool
		if err := rows.Scan(&row.StoreID, &row.StoreName, &row.ProductID, &row.ProductName, &price, &row.Stock, &gap, &daily, &upper, &noUpper); err != nil {
			return analytics.ReorderReport{}, fmt.Errorf("発注点を読めません: %w", err)
		}
		if noUpper { // 95% 点のない回。今の式で出すと、発注点が低く出るので、出さない
			return analytics.ReorderReport{}, analytics.ErrNoOutlook
		}
		if gap <= 1 { // 次の入庫が翌日なら、それまでに使う分がない
			continue
		}
		reordering := analytics.Reorder(row.Stock, daily, upper)
		if !reordering.Below {
			continue
		}
		row.ReorderPoint = reordering.ReorderPoint
		row.Shortfall = reordering.Shortfall
		row.NextDelivery = asOf.AddDate(0, 0, gap)
		row.StockoutExpected = reordering.StockoutExpected
		row.LostSales = analytics.Project(row.Stock, daily).Shortage * price
		row.Forecast = daily
		row.ReorderPoints = analytics.DailyReorderPoints(upper)
		switch {
		case row.Stock == 0:
			report.OutOfStock++
		case row.StockoutExpected:
			report.RunsOut++
		}
		found = append(found, row)
	}
	if err := rows.Err(); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return analytics.ReorderReport{}, fmt.Errorf("発注点を読めません: %w", err)
	}

	slices.SortFunc(found, analytics.CompareReorder)
	report.Total = len(found)
	report.Rows = found[:min(len(found), analytics.ReorderRows)]
	if err := s.addStockHistory(ctx, asOf, report.Rows); err != nil {
		return analytics.ReorderReport{}, err
	}
	return report, nil
}

// addStockHistory は、出す行の組だけ、直近 analytics.HistoryDays 日の終わりの在庫を足す（行のグラフ用。docs/adr/0053-reorder-point.md）。
func (s *Sales) addStockHistory(ctx context.Context, asOf time.Time, rows []analytics.ReorderRow) error {
	if len(rows) == 0 {
		return nil
	}
	stores, products := make([]int32, len(rows)), make([]int32, len(rows))
	for i, row := range rows {
		stores[i], products[i] = int32(row.StoreID), int32(row.ProductID)
	}
	found, err := s.pool.Query(ctx, `
		SELECT i.store_id::int, i.product_id, array_agg(i.stock_end ORDER BY i.day_date)::int[]
		FROM inventory_daily i
		WHERE i.day_date > $1::date - $2::int AND i.day_date <= $1::date
		  AND (i.store_id, i.product_id) IN (SELECT s, p FROM unnest($3::int[], $4::int[]) AS t(s, p))
		GROUP BY i.store_id, i.product_id`, asOf, analytics.HistoryDays, stores, products)
	if err != nil {
		return fmt.Errorf("在庫の推移を調べられません: %w", err)
	}
	defer found.Close()
	type pair struct{ store, product int }
	history := map[pair][]int{}
	for found.Next() {
		var store, product int
		var days []int
		if err := found.Scan(&store, &product, &days); err != nil {
			return fmt.Errorf("在庫の推移を読めません: %w", err)
		}
		history[pair{store, product}] = days
	}
	if err := found.Err(); err != nil {
		return fmt.Errorf("在庫の推移を読めません: %w", err)
	}
	for i := range rows {
		rows[i].History = history[pair{rows[i].StoreID, rows[i].ProductID}]
	}
	return nil
}
