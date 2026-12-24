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
// 店長がほかの店舗を指定したら access.ErrForbidden、組がなければ analytics.ErrNoItem、在庫と予測がそろわなければ analytics.ErrNoOutlook。
func (s *Sales) StockTrend(ctx context.Context, store, product int) (analytics.StockTrend, error) {
	scope, asOf, runID, err := s.outlookBasis(ctx, &store)
	if err != nil {
		return analytics.StockTrend{}, err
	}

	var basis reorderBasis
	err = basis.scan(s.pool.QueryRow(ctx, reorderSQL("i.store_id = $3 AND i.product_id = $4"), runID, asOf, *scope, product))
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
	risk, from := analytics.StockoutRisk(basis.stock, arrivals, basis.daily, basis.upper)
	trend := analytics.StockTrend{
		AsOf: asOf, StoreID: basis.storeID, StoreName: basis.storeName, ProductID: basis.productID, ProductName: basis.productName,
		Stock: basis.stock, OnOrder: onOrder,
		NextDelivery: asOf.AddDate(0, 0, basis.nextGap), NextOrderableDelivery: asOf.AddDate(0, 0, basis.orderableGap),
		ReorderPoint: reordering.ReorderPoint, Below: reordering.Below, Shortfall: reordering.Shortfall,
		StockoutExpected: reordering.StockoutExpected,
		LostSales:        analytics.ProjectArrivals(basis.stock, arrivals, basis.daily).Shortage * basis.price,
		Forecast:         basis.daily, Arrivals: arrivals, ReorderPoints: analytics.DailyReorderPoints(basis.daily, basis.upper),
		StockoutRisk: risk, RiskTier: analytics.RiskTier(risk), RiskFrom: analytics.RiskDay(asOf, from),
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
