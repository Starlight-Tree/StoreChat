package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"storechat/internal/analytics"
)

// StockTrend は、店舗 × 商品の 1 組の在庫の推移を返す（docs/adr/0065-stock-trend.md）。
// 今日の数は、発注点の一覧（ReorderPoints）と同じ計算。次の入庫が翌日の組も返すが、予測の期間がないので、発注点以下にしない。
// 店長がほかの店舗を指定したら access.ErrForbidden、組がなければ analytics.ErrNoItem、在庫と予測がそろわなければ analytics.ErrNoOutlook。
func (s *Sales) StockTrend(ctx context.Context, store, product int) (analytics.StockTrend, error) {
	scope, asOf, runID, err := s.outlookBasis(ctx, &store)
	if err != nil {
		return analytics.StockTrend{}, err
	}

	trend := analytics.StockTrend{AsOf: asOf}
	var price, gap int
	var daily, upper []float64
	var noUpper bool
	err = s.pool.QueryRow(ctx, `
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
		WHERE i.day_date = $2::date AND i.store_id = $3 AND i.product_id = $4
		GROUP BY i.store_id, st.store_name, i.product_id, p.product_name, p.base_price, i.stock_end, nd.gap`,
		runID, asOf, *scope, product).Scan(&trend.StoreID, &trend.StoreName, &trend.ProductID, &trend.ProductName, &price, &trend.Stock, &gap, &daily, &upper, &noUpper)
	if errors.Is(err, pgx.ErrNoRows) {
		return analytics.StockTrend{}, analytics.ErrNoItem
	}
	if err != nil {
		return analytics.StockTrend{}, fmt.Errorf("在庫の推移を調べられません: %w", err)
	}
	if noUpper { // 95% 点のない回は、発注点の一覧と同じく出さない
		return analytics.StockTrend{}, analytics.ErrNoOutlook
	}

	trend.NextDelivery = asOf.AddDate(0, 0, gap)
	trend.Forecast = daily
	trend.ReorderPoints = analytics.DailyReorderPoints(upper)
	trend.StockoutExpected = analytics.Project(trend.Stock, daily).Shortage > 0
	trend.LostSales = analytics.Project(trend.Stock, daily).Shortage * price
	if gap > 1 { // 次の入庫が翌日なら、一覧と同じく、発注点と比べない
		reordering := analytics.Reorder(trend.Stock, daily, upper)
		trend.ReorderPoint, trend.Below, trend.Shortfall = reordering.ReorderPoint, reordering.Below, reordering.Shortfall
	}

	days, err := s.pool.Query(ctx, `
		SELECT day_date, stock_end, received FROM inventory_daily
		WHERE store_id = $1 AND product_id = $2 AND day_date > $3::date - $4::int AND day_date <= $3::date
		ORDER BY day_date`, *scope, product, asOf, analytics.TrendDays)
	if err != nil {
		return analytics.StockTrend{}, fmt.Errorf("在庫の推移を調べられません: %w", err)
	}
	defer days.Close()
	for days.Next() {
		var day analytics.StockDay
		var date time.Time
		if err := days.Scan(&date, &day.Stock, &day.Received); err != nil {
			return analytics.StockTrend{}, fmt.Errorf("在庫の推移を読めません: %w", err)
		}
		day.Day = date
		trend.History = append(trend.History, day)
	}
	if err := days.Err(); err != nil {
		return analytics.StockTrend{}, fmt.Errorf("在庫の推移を読めません: %w", err)
	}
	return trend, nil
}
