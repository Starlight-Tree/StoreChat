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
// 今日の数は、発注点の一覧（ReorderPoints）と同じ計算（次に発注できる入庫の前の日まで。docs/adr/0066-order-lead-time.md）。
// 過去の発注の日の発注点・安全在庫は、その日に作った予測から出す（orderDays）。
// 店長がほかの店舗を指定したら access.ErrForbidden、組がなければ analytics.ErrNoItem、予測か、予測を作った日の在庫がなければ analytics.ErrNoOutlook。
func (s *Sales) StockTrend(ctx context.Context, store, product int) (analytics.StockTrend, error) {
	base, err := s.outlookBasis(ctx, &store)
	if err != nil {
		return analytics.StockTrend{}, err
	}
	asOf := base.asOf

	var basis reorderBasis
	err = basis.scan(s.pool.QueryRow(ctx, reorderSQL("i.store_id = $3 AND i.product_id = $4"), base.runID, asOf, *base.store, product))
	if errors.Is(err, pgx.ErrNoRows) {
		return analytics.StockTrend{}, analytics.ErrNoItem
	}
	if err != nil {
		return analytics.StockTrend{}, fmt.Errorf("在庫の推移を調べられません: %w", err)
	}
	if basis.noUpper { // 95% 点のない回は、発注点の一覧と同じく出さない
		return analytics.StockTrend{}, analytics.ErrNoOutlook
	}

	arrivals, onOrder := basis.arrivals()
	reordering := analytics.Reorder(basis.stock, arrivals, basis.daily, basis.upper)
	row := basis.row(asOf, arrivals, onOrder, reordering)
	trend := analytics.StockTrend{
		AsOf: asOf, StockThrough: base.stockThrough, StoreID: row.StoreID, StoreName: row.StoreName, ProductID: row.ProductID, ProductName: row.ProductName,
		Stock: row.Stock, OnOrder: row.OnOrder,
		NextDelivery: row.NextDelivery, NextOrderableDelivery: row.NextOrderableDelivery,
		ReorderPoint: row.ReorderPoint, Below: reordering.Below, Shortfall: row.Shortfall,
		StockoutExpected: row.StockoutExpected, LostSales: row.LostSales,
		Forecast: row.Forecast, Arrivals: row.Arrivals, ReorderPoints: row.ReorderPoints,
		StockoutRisk: row.StockoutRisk, RiskTier: row.RiskTier, RiskFrom: row.RiskFrom,
	}

	days, err := s.pool.Query(ctx, `
		SELECT i.day_date, i.stock_end, i.received, coalesce(s.units, 0) FROM inventory_daily i
		LEFT JOIN sales_daily s ON s.day_date = i.day_date AND s.store_id = i.store_id AND s.product_id = i.product_id
		WHERE i.store_id = $1 AND i.product_id = $2 AND i.day_date > $3::date - $4::int AND i.day_date <= $3::date
		ORDER BY i.day_date`, *base.store, product, asOf, analytics.TrendDays)
	if err != nil {
		return analytics.StockTrend{}, fmt.Errorf("在庫の推移を調べられません: %w", err)
	}
	defer days.Close()
	for days.Next() {
		var day analytics.StockDay
		var date time.Time
		if err := days.Scan(&date, &day.Stock, &day.Received, &day.Sold); err != nil {
			return analytics.StockTrend{}, fmt.Errorf("在庫の推移を読めません: %w", err)
		}
		day.Day = date
		trend.History = append(trend.History, day)
	}
	if err := days.Err(); err != nil {
		return analytics.StockTrend{}, fmt.Errorf("在庫の推移を読めません: %w", err)
	}
	if trend.OrderDays, err = s.orderDays(ctx, *base.store, product, asOf); err != nil {
		return analytics.StockTrend{}, err
	}
	return trend, nil
}

// orderDays は、直近 analytics.TrendDays 日の発注の日と、その前の最後の 1 回を、古い順に返す（docs/adr/0091-past-order-points.md）。
// 発注の日は、入庫の日の、入荷までの日数（無ければ 1 日）だけ前の日。値は、その日までのデータで作った、いちばん新しい回の予測から、
// 今日の発注点（reorderSQL）と同じ窓（翌日から、次に発注できる入庫の前の日まで）で出す。発注は、その日までに出したものだけを数える。
// 回が無い日と、95% 点の無い回の日は、返さない。入庫の曜日と入荷までの日数は、今のマスタの値を過去にも当てる。
func (s *Sales) orderDays(ctx context.Context, store, product int, asOf time.Time) ([]analytics.OrderDay, error) {
	rows, err := s.pool.Query(ctx, `
		WITH item AS (
		  SELECT p.category_id, coalesce(lt.lead_days, 1)::int AS lead
		  FROM products p LEFT JOIN lead_times lt ON lt.product_id = p.product_id
		  WHERE p.product_id = $2),
		ordering AS (
		  SELECT $3::date - ago AS day, item.lead,
		         (SELECT min(g.n) FROM generate_series(1, 14) AS g(n)
		          JOIN delivery_schedules ds ON ds.store_id = $1 AND ds.category_id = item.category_id
		           AND ds.day_of_week = extract(isodow FROM $3::date - ago + g.n)::int
		          WHERE g.n > item.lead)::int AS gap
		  FROM item CROSS JOIN generate_series(0, $4::int + 13) AS ago
		  WHERE EXISTS (SELECT 1 FROM delivery_schedules ds WHERE ds.store_id = $1 AND ds.category_id = item.category_id
		                 AND ds.day_of_week = extract(isodow FROM $3::date - ago + item.lead)::int)),
		shown AS (
		  SELECT * FROM ordering
		  WHERE day >= coalesce((SELECT max(day) FROM ordering WHERE day <= $3::date - $4::int + 1), $3::date - $4::int + 1))
		SELECT o.day, o.day + o.gap - o.lead,
		       i.stock_end + coalesce((SELECT sum(po.units) FROM purchase_orders po
		                               WHERE po.store_id = $1 AND po.product_id = $2
		                                 AND po.day_date <= o.day AND po.arrives_on > o.day AND po.arrives_on < o.day + o.gap), 0)::int,
		       array_agg(f.predicted_units::float8 ORDER BY f.target_date)::float8[],
		       array_agg(f.upper_units::float8 ORDER BY f.target_date)::float8[]
		FROM shown o
		JOIN inventory_daily i ON i.store_id = $1 AND i.product_id = $2 AND i.day_date = o.day
		JOIN LATERAL (SELECT run_id FROM forecast_runs WHERE trained_until = o.day ORDER BY run_id DESC LIMIT 1) r ON true
		JOIN forecasts f ON f.run_id = r.run_id AND f.store_id = $1 AND f.product_id = $2
		     AND f.target_date > o.day AND f.target_date < o.day + o.gap
		GROUP BY o.day, o.gap, o.lead, i.stock_end
		HAVING bool_and(f.upper_units IS NOT NULL)
		ORDER BY o.day`, store, product, asOf, analytics.TrendDays)
	if err != nil {
		return nil, fmt.Errorf("過去の発注の日を調べられません: %w", err)
	}
	defer rows.Close()
	var found []analytics.OrderDay
	for rows.Next() {
		var day analytics.OrderDay
		var daily, upper []float64
		if err := rows.Scan(&day.Day, &day.NextOrderDay, &day.StockWithOnOrder, &daily, &upper); err != nil {
			return nil, fmt.Errorf("過去の発注の日を読めません: %w", err)
		}
		day.ReorderPoint, day.ReorderLine, day.SafetyStock = analytics.OrderLevels(daily, upper)
		found = append(found, day)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("過去の発注の日を読めません: %w", err)
	}
	return found, nil
}
