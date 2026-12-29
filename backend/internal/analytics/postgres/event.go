package postgres

import (
	"context"
	"fmt"
	"slices"

	"storechat/internal/analytics"
)

// eventSQL は、予測の期間に入った行事の、店舗 × 行事の商品ごとの、入庫の曜日・入荷までの日数・在庫・予測・届く数
// （docs/adr/0079-event-order-deadline.md）。$1 は予測の回、$2 は予測を作った日、$3 は店舗（無ければ全店舗）、$4 は見る日数。
// まだ扱っていない商品は、在庫の行がないので 0。予測のない組は出ない。発注は、予測を作った日までに出したものだけを数える。
const eventSQL = `
	SELECT e.event_name, e.event_date, st.store_id::int, st.store_name, p.product_id, p.product_name, coalesce(lt.lead_days, 1)::int,
	       (SELECT coalesce(array_agg(ds.day_of_week::int), '{}') FROM delivery_schedules ds
	        WHERE ds.store_id = st.store_id AND ds.category_id = p.category_id)::int[],
	       coalesce(i.stock_end, 0)::int, f.days, f.daily, f.upper, f.no_upper,
	       (SELECT coalesce(array_agg(po.arrives_on - $2::date ORDER BY po.arrives_on), '{}')::int[] FROM purchase_orders po
	        WHERE po.store_id = st.store_id AND po.product_id = p.product_id AND po.day_date <= $2::date AND po.arrives_on > $2::date AND po.arrives_on <= $2::date + $4::int),
	       (SELECT coalesce(array_agg(po.units ORDER BY po.arrives_on), '{}')::int[] FROM purchase_orders po
	        WHERE po.store_id = st.store_id AND po.product_id = p.product_id AND po.day_date <= $2::date AND po.arrives_on > $2::date AND po.arrives_on <= $2::date + $4::int)
	FROM event_dates e
	JOIN event_products ep ON ep.event_id = e.event_id
	JOIN products p ON p.product_id = ep.product_id
	CROSS JOIN stores st
	JOIN LATERAL (
	  SELECT array_agg((target_date - $2::date)::int) AS days, array_agg(predicted_units::float8) AS daily,
	         array_agg(coalesce(upper_units, 0)::float8) AS upper, bool_or(upper_units IS NULL) AS no_upper
	  FROM forecasts
	  WHERE run_id = $1 AND store_id = st.store_id AND product_id = p.product_id
	    AND target_date > $2::date AND target_date <= $2::date + $4::int
	  HAVING count(*) > 0) f ON true
	LEFT JOIN lead_times lt ON lt.product_id = p.product_id
	LEFT JOIN inventory_daily i ON i.day_date = $2::date AND i.store_id = st.store_id AND i.product_id = p.product_id
	WHERE e.event_date > $2::date AND e.event_date <= $2::date + $4::int AND ($3::int IS NULL OR st.store_id = $3)`

// EventDeadlines は、予測の期間に入った行事の、足りない見込みの組を、発注の期限の早い順に返す。
// store の扱いと、出せないときは ReorderPoints と同じ（analytics.ErrNoOutlook）。
func (s *Sales) EventDeadlines(ctx context.Context, store *int) (analytics.EventReport, error) {
	basis, err := s.outlookBasis(ctx, store)
	if err != nil {
		return analytics.EventReport{}, err
	}
	asOf := basis.asOf
	rows, err := s.pool.Query(ctx, eventSQL, basis.runID, asOf, basis.store, analytics.EventHorizon)
	if err != nil {
		return analytics.EventReport{}, fmt.Errorf("行事の発注の期限を調べられません: %w", err)
	}
	defer rows.Close()

	report := analytics.EventReport{AsOf: asOf, StockThrough: basis.stockThrough}
	for rows.Next() {
		var row analytics.EventRow
		var leadDays int
		var weekdays, days, arrivalDays, arrivalUnits []int
		var predicted, high []float64
		var noUpper bool
		if err := rows.Scan(&row.EventName, &row.EventDate, &row.StoreID, &row.StoreName, &row.ProductID, &row.ProductName, &leadDays,
			&weekdays, &row.Stock, &days, &predicted, &high, &noUpper, &arrivalDays, &arrivalUnits); err != nil {
			return analytics.EventReport{}, fmt.Errorf("行事の発注の期限を読めません: %w", err)
		}
		if noUpper { // 95% 点のない回。要る数が出せない
			return analytics.EventReport{}, analytics.ErrNoOutlook
		}
		schedule, ok := analytics.ScheduleEvent(asOf, int(row.EventDate.Sub(asOf).Hours()/24), weekdays, leadDays)
		if !ok { // 入庫の予定がない店舗
			continue
		}
		daily, upper := make([]float64, analytics.EventHorizon), make([]float64, analytics.EventHorizon)
		for k, day := range days {
			daily[day-1], upper[day-1] = predicted[k], high[k]
		}
		arrivals := make([]int, analytics.EventHorizon)
		for k, day := range arrivalDays {
			arrivals[day-1] += arrivalUnits[k]
		}
		need := analytics.NeedForEvent(row.Stock, arrivals, daily, upper, schedule)
		if need.Shortfall == 0 {
			continue
		}
		row.Delivery, row.OrderBy = asOf.AddDate(0, 0, schedule.Delivery), asOf.AddDate(0, 0, schedule.OrderBy)
		row.DaysLeft, row.Overdue = schedule.OrderBy, schedule.OrderBy <= 0
		row.Needed, row.OnOrder, row.Shortfall = need.Needed, need.OnOrder, need.Shortfall
		report.Rows = append(report.Rows, row)
	}
	if err := rows.Err(); err != nil {
		return analytics.EventReport{}, fmt.Errorf("行事の発注の期限を読めません: %w", err)
	}
	slices.SortFunc(report.Rows, analytics.CompareEvents)
	return report, nil
}
