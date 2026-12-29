package postgres

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

// 月別の売上に出す月の数
const trendMonths = 12

// MonthlyReport は、集計のページの数を、集計テーブル（agg_*）から読む（docs/adr/0042-warehouse-batch.md）。
// データが月の途中までの月だけ、前の年の数を、日ごとの表から同じ日まで足す（docs/adr/0088-month-to-date.md）。
// month が nil なら、集計テーブルにある最後の月。storeID が nil なら、見られる店舗の全部。
// 店長は担当の店舗だけで、ほかの店舗を指定すると access.ErrForbidden。割り算は、ここではしない（analytics.Sums）。
func (s *Sales) MonthlyReport(ctx context.Context, month *time.Time, storeID *int) (analytics.MonthlyReport, error) {
	report := analytics.MonthlyReport{}
	names, err := s.storeNames(ctx)
	if err != nil {
		return report, err
	}
	// 店長は、担当の店舗だけを選べる
	report.Choices = names
	if limited, ok := access.Limited(ctx); ok {
		if storeID != nil && *storeID != limited.ID {
			return report, access.ErrForbidden
		}
		storeID = &limited.ID
		report.Choices = slices.DeleteFunc(slices.Clone(names), func(store analytics.StoreRef) bool { return store.ID != limited.ID })
	}
	if storeID != nil {
		i := slices.IndexFunc(report.Choices, func(store analytics.StoreRef) bool { return store.ID == *storeID })
		if i < 0 {
			return report, fmt.Errorf("%w: ない店舗です", analytics.ErrInvalidQuery)
		}
		report.Scope = &report.Choices[i]
	}

	if report.Months, err = s.aggregateMonths(ctx); err != nil {
		return report, err
	}
	if len(report.Months) == 0 {
		return report, analytics.ErrNoAggregates
	}
	report.Month = report.Months[0]
	if month != nil {
		report.Month = analytics.FirstOfMonth(*month)
		if !slices.ContainsFunc(report.Months, report.Month.Equal) {
			return report, fmt.Errorf("%w: 集計のない月です", analytics.ErrInvalidQuery)
		}
	}

	_, last, err := s.DataPeriod(ctx)
	if err != nil {
		return report, err
	}
	report.From, report.To = analytics.MonthPeriod(report.Month, last)
	report.CompareFrom, report.CompareTo = analytics.PeriodMonthsAgo(report.From, report.To, analytics.PreviousYear.MonthsBefore())
	var sameDays map[int]analytics.Sums // 前の年の、同じ日までの数。まるごとの月では nil
	if report.Partial() {
		if sameDays, err = s.sameDaysLastYear(ctx, report); err != nil {
			return report, err
		}
	}

	if err := s.readStoreFigures(ctx, &report, names, sameDays); err != nil {
		return report, err
	}
	if err := s.readTrend(ctx, &report, sameDays); err != nil {
		return report, err
	}
	if err := s.readHours(ctx, &report); err != nil {
		return report, err
	}
	if err := s.readProducts(ctx, &report); err != nil {
		return report, err
	}
	return report, nil
}

// scopeID は、絞った店舗の番号。絞らないときは nil（SQL に渡す）。
func scopeID(report analytics.MonthlyReport) *int {
	if report.Scope == nil {
		return nil
	}
	return &report.Scope.ID
}

func (s *Sales) storeNames(ctx context.Context) ([]analytics.StoreRef, error) {
	rows, err := s.pool.Query(ctx, "SELECT store_id::int, store_name FROM stores ORDER BY store_id")
	if err != nil {
		return nil, fmt.Errorf("店舗を読めません: %w", err)
	}
	stores, err := pgx.CollectRows(rows, pgx.RowToStructByPos[analytics.StoreRef])
	if err != nil {
		return nil, fmt.Errorf("店舗を読めません: %w", err)
	}
	return stores, nil
}

// aggregateMonths は、集計テーブルにある月を、新しい順に返す。
func (s *Sales) aggregateMonths(ctx context.Context) ([]time.Time, error) {
	rows, err := s.pool.Query(ctx, "SELECT DISTINCT year_month FROM agg_store_month ORDER BY year_month DESC")
	if err != nil {
		return nil, fmt.Errorf("集計の月を読めません: %w", err)
	}
	months, err := pgx.CollectRows(rows, pgx.RowTo[time.Time])
	if err != nil {
		return nil, fmt.Errorf("集計の月を読めません: %w", err)
	}
	return months, nil
}

// sameDaysLastYear は、前の年の、比べる期間（CompareFrom〜CompareTo）の売上と客数を、日ごとの表から、店舗ごとに足す。記録のない店舗は入らない。
func (s *Sales) sameDaysLastYear(ctx context.Context, report analytics.MonthlyReport) (map[int]analytics.Sums, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT store_id::int, sum(sales_amount)::bigint, sum(customers)::bigint FROM (
		  SELECT store_id, sales_amount, 0 AS customers FROM sales_daily WHERE day_date BETWEEN $1 AND $2
		  UNION ALL
		  SELECT store_id, 0, customers FROM store_daily WHERE day_date BETWEEN $1 AND $2
		) AS daily
		WHERE $3::int IS NULL OR store_id = $3
		GROUP BY store_id`, report.CompareFrom, report.CompareTo, scopeID(report))
	if err != nil {
		return nil, fmt.Errorf("前の年の同じ日までの数を読めません: %w", err)
	}
	defer rows.Close()
	found := map[int]analytics.Sums{}
	for rows.Next() {
		var (
			store int
			sums  analytics.Sums
		)
		if err := rows.Scan(&store, &sums.Sales, &sums.Customers); err != nil {
			return nil, fmt.Errorf("前の年の同じ日までの数を読めません: %w", err)
		}
		found[store] = sums
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("前の年の同じ日までの数を読めません: %w", err)
	}
	return found, nil
}

// readStoreFigures は、店舗ごとの、その月と前の年の同じ月の数を読み、合計を出す。sameDays があれば、前の年はその数にする。
func (s *Sales) readStoreFigures(ctx context.Context, report *analytics.MonthlyReport, names []analytics.StoreRef, sameDays map[int]analytics.Sums) error {
	lastYear := report.Month.AddDate(-1, 0, 0)
	rows, err := s.pool.Query(ctx, `
		SELECT year_month, store_id::int, sales_amount, units, customers, month_end_stock, received,
		       stockout_item_days::bigint, item_days::bigint, stock_day_sum, stock_days::int,
		       visits::bigint, visiting_members::bigint, repeat_members::bigint, member_amount
		FROM agg_store_month
		WHERE year_month IN ($1, $2) AND ($3::int IS NULL OR store_id = $3)
		ORDER BY store_id`, report.Month, lastYear, scopeID(*report))
	if err != nil {
		return fmt.Errorf("店舗ごとの集計を読めません: %w", err)
	}
	defer rows.Close()
	current := map[int]analytics.Sums{}
	before := map[int]analytics.Sums{}
	for rows.Next() {
		var (
			ym    time.Time
			store int
			sums  analytics.Sums
		)
		if err := rows.Scan(&ym, &store, &sums.Sales, &sums.Units, &sums.Customers, &sums.MonthEndStock, &sums.Received,
			&sums.StockoutItemDays, &sums.ItemDays, &sums.StockDaySum, &sums.StockDays,
			&sums.Visits, &sums.VisitingMembers, &sums.RepeatMembers, &sums.MemberAmount); err != nil {
			return fmt.Errorf("店舗ごとの集計を読めません: %w", err)
		}
		if ym.Equal(report.Month) {
			current[store] = sums
		} else {
			before[store] = sums
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("店舗ごとの集計を読めません: %w", err)
	}

	if sameDays != nil {
		before = sameDays
	}

	var total, totalBefore analytics.Sums
	haveBefore := false
	for _, store := range names {
		sums, ok := current[store.ID]
		if !ok {
			continue
		}
		figures := analytics.Figures{Sums: sums}
		// 前の年は、両方の月に記録がある店舗だけ（まだ開いていなかった・閉店した店舗を、比べる数に混ぜない）
		if last := before[store.ID]; !last.Empty() && !sums.Empty() {
			figures.LastYear = &last
			totalBefore, haveBefore = totalBefore.Plus(last), true
		}
		total = total.Plus(sums)
		report.Stores = append(report.Stores, analytics.StoreFigures{StoreID: store.ID, StoreName: store.Name, Figures: figures})
	}
	report.Total = analytics.Figures{Sums: total}
	if haveBefore {
		report.Total.LastYear = &totalBefore
	}
	// 地域の小計は、全店を見るときだけ（店長は、いつも担当の店舗に絞られている）
	if report.Scope == nil {
		return s.readRegions(ctx, report)
	}
	return nil
}

// readRegions は、店舗ごとの数を、地域ごとに足す。前の年は、行がある店舗だけを足す（合計と同じ）。
func (s *Sales) readRegions(ctx context.Context, report *analytics.MonthlyReport) error {
	rows, err := s.pool.Query(ctx, `
		SELECT s.store_id::int, r.region_id::int, r.region_name
		FROM stores s JOIN regions r USING (region_id) ORDER BY r.region_id, s.store_id`)
	if err != nil {
		return fmt.Errorf("店舗の地域を読めません: %w", err)
	}
	defer rows.Close()
	figures := map[int]analytics.Figures{}
	for _, store := range report.Stores {
		figures[store.StoreID] = store.Figures
	}
	for rows.Next() {
		var (
			store  int
			region analytics.RegionFigures
		)
		if err := rows.Scan(&store, &region.RegionID, &region.RegionName); err != nil {
			return fmt.Errorf("店舗の地域を読めません: %w", err)
		}
		month, ok := figures[store]
		if !ok {
			continue
		}
		// 地域の順に並んでいるので、同じ地域は、最後の行に足す
		if last := len(report.Regions) - 1; last < 0 || report.Regions[last].RegionID != region.RegionID {
			report.Regions = append(report.Regions, region)
		}
		subtotal := &report.Regions[len(report.Regions)-1]
		subtotal.Sums = subtotal.Sums.Plus(month.Sums)
		if month.LastYear != nil {
			before := *month.LastYear
			if subtotal.LastYear != nil {
				before = subtotal.LastYear.Plus(before)
			}
			subtotal.LastYear = &before
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("店舗の地域を読めません: %w", err)
	}
	return nil
}

// readTrend は、その月までの 12 か月の売上と客数を、前の年の同じ月と対にして読む。データのない月は 0、前の年は nil。
// sameDays があれば、最後の月（report.Month）の前の年は、その数の合計にする。
func (s *Sales) readTrend(ctx context.Context, report *analytics.MonthlyReport, sameDays map[int]analytics.Sums) error {
	first := report.Month.AddDate(0, -(trendMonths*2 - 1), 0)
	rows, err := s.pool.Query(ctx, `
		SELECT year_month, sum(sales_amount)::bigint, sum(customers)::bigint FROM agg_store_month
		WHERE year_month BETWEEN $1 AND $2 AND ($3::int IS NULL OR store_id = $3)
		GROUP BY year_month`, first, report.Month, scopeID(*report))
	if err != nil {
		return fmt.Errorf("月別の推移を読めません: %w", err)
	}
	defer rows.Close()
	type sums struct{ sales, customers int64 }
	months := map[string]sums{}
	for rows.Next() {
		var (
			ym    time.Time
			month sums
		)
		if err := rows.Scan(&ym, &month.sales, &month.customers); err != nil {
			return fmt.Errorf("月別の推移を読めません: %w", err)
		}
		months[ym.Format(monthKey)] = month
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("月別の推移を読めません: %w", err)
	}
	if sameDays != nil {
		var before sums
		for _, store := range sameDays {
			before.sales += store.Sales
			before.customers += store.Customers
		}
		months[report.CompareFrom.Format(monthKey)] = before
	}
	for i := trendMonths - 1; i >= 0; i-- {
		point := report.Month.AddDate(0, -i, 0)
		now := months[point.Format(monthKey)]
		trend := analytics.TrendPoint{Month: point, Sales: now.sales, Customers: now.customers}
		if before := months[point.AddDate(-1, 0, 0).Format(monthKey)]; before != (sums{}) {
			trend.SalesLastYear, trend.CustomersLastYear = &before.sales, &before.customers
		}
		report.Trend = append(report.Trend, trend)
	}
	return nil
}

const monthKey = "2006-01"

// readHours は、その月の時間帯別の売上を、時間の順に読む。
func (s *Sales) readHours(ctx context.Context, report *analytics.MonthlyReport) error {
	rows, err := s.pool.Query(ctx, `
		SELECT hour::int, sum(sales_amount)::bigint FROM agg_store_hour_month
		WHERE year_month = $1 AND ($2::int IS NULL OR store_id = $2)
		GROUP BY hour ORDER BY hour`, report.Month, scopeID(*report))
	if err != nil {
		return fmt.Errorf("時間帯別の売上を読めません: %w", err)
	}
	if report.Hours, err = pgx.CollectRows(rows, pgx.RowToStructByPos[analytics.HourSales]); err != nil {
		return fmt.Errorf("時間帯別の売上を読めません: %w", err)
	}
	return nil
}

// readProducts は、その月の商品の集計を、売上の大きい順に読む。全店は商品 × 月、店舗を選ぶと店舗 × 商品 × 月から。
func (s *Sales) readProducts(ctx context.Context, report *analytics.MonthlyReport) error {
	query, args := `
		SELECT p.product_id::int, c.category_id::int, p.product_name, c.category_name,
		       a.sales_amount, a.units, a.stockout_days::bigint, a.item_days::bigint, a.sales_rank, a.cumulative_sales, a.abc_class
		FROM agg_product_month a JOIN products p USING (product_id) JOIN categories c USING (category_id)
		WHERE a.year_month = $1 ORDER BY a.sales_rank`, []any{report.Month}
	if id := scopeID(*report); id != nil {
		query, args = `
		SELECT p.product_id::int, c.category_id::int, p.product_name, c.category_name,
		       a.sales_amount, a.units, a.stockout_days::bigint, a.item_days::bigint, a.sales_rank, a.cumulative_sales, a.abc_class
		FROM agg_store_product_month a JOIN products p USING (product_id) JOIN categories c USING (category_id)
		WHERE a.year_month = $1 AND a.store_id = $2 ORDER BY a.sales_rank`, []any{report.Month, *id}
	}
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("商品の集計を読めません: %w", err)
	}
	if report.Products, err = pgx.CollectRows(rows, pgx.RowToStructByPos[analytics.ProductMonth]); err != nil {
		return fmt.Errorf("商品の集計を読めません: %w", err)
	}
	return nil
}
