package postgres

import (
	"context"
	"fmt"
	"time"

	"storechat/internal/analytics"
)

// StockoutRisks は、欠品リスクが高い組の全部を、理由と発注の期限を付けて返す（docs/adr/0081-ask-about-stockout-risk.md）。
// 組・数・並びは、発注点の一覧（ReorderPoints）と同じ行から取る。store の扱いと、出せないときも同じ（analytics.ErrNoOutlook）。
func (s *Sales) StockoutRisks(ctx context.Context, store *int) (analytics.StockoutRiskReport, error) {
	basis, rows, err := s.reorderRows(ctx, store)
	if err != nil {
		return analytics.StockoutRiskReport{}, err
	}
	asOf := basis.asOf
	report := analytics.StockoutRiskReport{AsOf: asOf}
	for _, row := range rows {
		if row.RiskTier == analytics.RiskHigh {
			report.Items = append(report.Items, analytics.StockoutItem{ReorderRow: row})
		}
	}
	if err := s.addStockoutRecords(ctx, asOf, report.Items); err != nil {
		return analytics.StockoutRiskReport{}, err
	}
	return report, nil
}

// addStockoutRecords は、組ごとに、カテゴリ・発注の期限・直近の記録（届かなかった入庫と、売れ方）を足し、理由を決める。
func (s *Sales) addStockoutRecords(ctx context.Context, asOf time.Time, items []analytics.StockoutItem) error {
	if len(items) == 0 {
		return nil
	}
	stores, products := make([]int32, len(items)), make([]int32, len(items))
	for i, item := range items {
		stores[i], products[i] = int32(item.StoreID), int32(item.ProductID)
	}
	rows, err := s.pool.Query(ctx, `
		SELECT q.n::int, c.category_name, coalesce(lt.lead_days, 1)::int, coalesce(missed.units, 0)::int, missed.last_day,
		       coalesce(sold.recent, 0)::float8 / $4::int, coalesce(sold.usual, 0)::float8 / $5::int
		FROM unnest($2::int[], $3::int[]) WITH ORDINALITY AS q(store_id, product_id, n)
		JOIN products p ON p.product_id = q.product_id
		JOIN categories c ON c.category_id = p.category_id
		LEFT JOIN lead_times lt ON lt.product_id = q.product_id
		CROSS JOIN LATERAL (
		  SELECT sum(po.units) AS units, max(po.arrives_on) AS last_day
		  FROM purchase_orders po
		  JOIN inventory_daily i ON i.store_id = po.store_id AND i.product_id = po.product_id AND i.day_date = po.arrives_on
		  WHERE po.store_id = q.store_id AND po.product_id = q.product_id AND i.received = 0
		    AND po.arrives_on > $1::date - $4::int AND po.arrives_on <= $1::date) AS missed
		CROSS JOIN LATERAL (
		  SELECT sum(d.units) FILTER (WHERE d.day_date > $1::date - $4::int) AS recent,
		         sum(d.units) FILTER (WHERE d.day_date <= $1::date - $4::int) AS usual
		  FROM sales_daily d
		  WHERE d.store_id = q.store_id AND d.product_id = q.product_id
		    AND d.day_date > $1::date - $4::int - $5::int AND d.day_date <= $1::date) AS sold`,
		asOf, stores, products, analytics.RecentDays, analytics.UsualDays)
	if err != nil {
		return fmt.Errorf("欠品リスクの記録を調べられません: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var n, leadDays int
		var missedOn *time.Time
		var found analytics.StockoutItem
		if err := rows.Scan(&n, &found.Category, &leadDays, &found.MissedUnits, &missedOn, &found.WeekUnits, &found.UsualUnits); err != nil {
			return fmt.Errorf("欠品リスクの記録を読めません: %w", err)
		}
		item := &items[n-1]
		found.ReorderRow = item.ReorderRow
		found.OrderBy = item.NextOrderableDelivery.AddDate(0, 0, -leadDays)
		if missedOn != nil {
			found.MissedOn = *missedOn
		}
		found.Reason = analytics.ReasonOf(found.MissedUnits, found.WeekUnits, found.UsualUnits)
		*item = found
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("欠品リスクの記録を読めません: %w", err)
	}
	return nil
}
