package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"storechat/internal/analytics"
)

// ReorderPoints は、データの最後の日の在庫が発注点以下の、店舗 × 商品を、不足の目安の多い順に返す（docs/adr/0053-reorder-point.md）。
// 発注点は、次の入庫の前の日までの予測の合計と、直近 analytics.SpreadDays 日の販売数のばらつきから決める（analytics.Reorder）。
// 次の入庫が翌日の組は出ない。store の扱いと、出せないときは Outlook と同じ（analytics.ErrNoOutlook）。
func (s *Sales) ReorderPoints(ctx context.Context, store *int) (analytics.ReorderReport, error) {
	store, asOf, runID, err := s.outlookBasis(ctx, store)
	if err != nil {
		return analytics.ReorderReport{}, err
	}

	// 次の入庫の日は、Outlook と同じ。ばらつきは、行のある日の合計と 2 乗の合計だけを取り、日数は analytics.SpreadDays のまま扱う（販売のない日は 0 個）
	rows, err := s.pool.Query(ctx, `
		WITH next_delivery AS (
		  SELECT ds.store_id, ds.category_id, min(g.n)::int AS gap
		  FROM delivery_schedules ds, generate_series(1, 7) AS g(n)
		  WHERE extract(isodow FROM $2::date + g.n)::int = ds.day_of_week
		  GROUP BY ds.store_id, ds.category_id),
		recent AS (
		  SELECT store_id, product_id, sum(units)::float8 AS total, sum(units::bigint * units)::float8 AS squares
		  FROM sales_daily
		  WHERE day_date > $2::date - $4::int AND day_date <= $2::date AND ($3::int IS NULL OR store_id = $3)
		  GROUP BY store_id, product_id)
		SELECT i.store_id::int, st.store_name, i.product_id, p.product_name, i.stock_end, nd.gap,
		       coalesce(r.total, 0), coalesce(r.squares, 0),
		       coalesce(array_agg(f.predicted_units::float8 ORDER BY f.target_date) FILTER (WHERE f.target_date IS NOT NULL), '{}')::float8[]
		FROM inventory_daily i
		JOIN products p ON p.product_id = i.product_id
		JOIN stores st ON st.store_id = i.store_id
		JOIN next_delivery nd ON nd.store_id = i.store_id AND nd.category_id = p.category_id
		LEFT JOIN recent r ON r.store_id = i.store_id AND r.product_id = i.product_id
		LEFT JOIN forecasts f ON f.run_id = $1 AND f.store_id = i.store_id AND f.product_id = i.product_id
		     AND f.target_date > $2::date AND f.target_date < $2::date + nd.gap
		WHERE i.day_date = $2::date AND ($3::int IS NULL OR i.store_id = $3)
		GROUP BY i.store_id, st.store_name, i.product_id, p.product_name, i.stock_end, nd.gap, r.total, r.squares`,
		runID, asOf, store, analytics.SpreadDays)
	if err != nil {
		return analytics.ReorderReport{}, fmt.Errorf("発注点を調べられません: %w", err)
	}
	defer rows.Close()

	report := analytics.ReorderReport{AsOf: asOf}
	var found []analytics.ReorderRow
	for rows.Next() {
		var row analytics.ReorderRow
		var gap int
		var total, squares float64
		var daily []float64
		if err := rows.Scan(&row.StoreID, &row.StoreName, &row.ProductID, &row.ProductName, &row.Stock, &gap, &total, &squares, &daily); err != nil {
			return analytics.ReorderReport{}, fmt.Errorf("発注点を読めません: %w", err)
		}
		if gap <= 1 { // 次の入庫が翌日なら、それまでに使う分がない
			continue
		}
		reordering := analytics.Reorder(row.Stock, daily, total, squares)
		if !reordering.Below {
			continue
		}
		row.ReorderPoint = reordering.ReorderPoint
		row.Shortfall = reordering.Shortfall
		row.NextDelivery = asOf.AddDate(0, 0, gap)
		row.StockoutExpected = reordering.StockoutExpected
		found = append(found, row)
	}
	if err := rows.Err(); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return analytics.ReorderReport{}, fmt.Errorf("発注点を読めません: %w", err)
	}

	slices.SortFunc(found, func(a, b analytics.ReorderRow) int {
		switch {
		case a.Shortfall != b.Shortfall:
			return b.Shortfall - a.Shortfall
		case a.StoreID != b.StoreID:
			return a.StoreID - b.StoreID
		default:
			return a.ProductID - b.ProductID
		}
	})
	report.Total = len(found)
	report.Rows = found[:min(len(found), analytics.ReorderRows)]
	return report, nil
}
