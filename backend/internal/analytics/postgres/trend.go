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
		SELECT day_date, stock_end, received FROM inventory_daily
		WHERE store_id = $1 AND product_id = $2 AND day_date > $3::date - $4::int AND day_date <= $3::date
		ORDER BY day_date`, *base.store, product, asOf, analytics.TrendDays)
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
