package postgres

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

// changeDays は、今の期間（$1〜$2）と比べる期間（$3〜$4）の日と、その種類。比べる期間は、いつも今の期間より前
const changeDays = `WITH d AS (
	  SELECT day_date, day_date >= $1::date AS is_now,
	         CASE WHEN day_of_week >= 6 THEN 'weekend' WHEN is_holiday THEN 'holiday' ELSE 'weekday' END AS kind
	  FROM calendar_days
	  WHERE day_date BETWEEN $1::date AND $2::date OR day_date BETWEEN $3::date AND $4::date)
	`

// SalesChange は、1 つの月の売上の、前の月か前の年の同じ月との差を、客数・客単価・店舗・カテゴリ・暦に分ける
// （docs/adr/0080-why-sales-changed.md）。店長は、担当の店舗だけ（ほかの店舗の指定は access.ErrForbidden）。
// 比べる期間のデータがなければ analytics.ErrNoComparison。
func (s *Sales) SalesChange(ctx context.Context, query analytics.ChangeQuery) (analytics.SalesChange, error) {
	store := query.Store
	if own := access.StoreID(ctx); own != nil {
		if store != nil && *store != *own {
			return analytics.SalesChange{}, access.ErrForbidden
		}
		store = own
	}
	first, last, err := s.DataPeriod(ctx)
	if err != nil {
		return analytics.SalesChange{}, err
	}
	month, err := s.monthOrLatest(ctx, query.Month)
	if err != nil {
		return analytics.SalesChange{}, err
	}
	change := analytics.SalesChange{From: month, To: month.AddDate(0, 1, -1), Compare: query.Compare}
	if change.To.After(last) {
		change.To = last
	}
	change.CompareFrom, change.CompareTo = analytics.PeriodMonthsAgo(change.From, change.To, query.Compare.MonthsBefore())
	if query.Compare.MonthsBefore() == 0 || change.CompareFrom.Before(analytics.FirstOfMonth(first)) {
		return analytics.SalesChange{}, analytics.ErrNoComparison
	}
	span := []any{change.From, change.To, change.CompareFrom, change.CompareTo}

	days, err := s.changeSales(ctx, &change, span, store)
	if err != nil {
		return analytics.SalesChange{}, err
	}
	if change.Before.Sales == 0 {
		return analytics.SalesChange{}, analytics.ErrNoComparison
	}
	change.Calendar = analytics.CalendarChange(days)
	if customers, spend, ok := analytics.SplitChange(change.Now, change.Before); ok {
		change.Split = &analytics.Split{Customers: customers, Spend: spend}
	}

	if now, before, ok, err := s.nowAndBefore(ctx, `
		SELECT sum(stockout_item_days) FILTER (WHERE year_month = $1::date)::float8 / nullif(sum(item_days) FILTER (WHERE year_month = $1::date), 0),
		       sum(stockout_item_days) FILTER (WHERE year_month = $2::date)::float8 / nullif(sum(item_days) FILTER (WHERE year_month = $2::date), 0)
		FROM agg_store_month WHERE year_month IN ($1::date, $2::date) AND ($3::int IS NULL OR store_id = $3)`,
		change.From, analytics.FirstOfMonth(change.CompareFrom), store); err != nil {
		return analytics.SalesChange{}, fmt.Errorf("欠品率を比べられません: %w", err)
	} else if ok {
		change.StockoutRate = analytics.StockoutShift(now, before)
	}
	if now, before, ok, err := s.nowAndBefore(ctx, `
		SELECT (avg(mean_temp_tenths) FILTER (WHERE day_date >= $1::date) / 10)::float8,
		       (avg(mean_temp_tenths) FILTER (WHERE day_date <= $4::date) / 10)::float8
		FROM weather_daily
		WHERE (day_date BETWEEN $1::date AND $2::date OR day_date BETWEEN $3::date AND $4::date)
		  AND region_id IN (SELECT region_id FROM stores WHERE $5::int IS NULL OR store_id = $5)`,
		append(slices.Clone(span), store)...); err != nil {
		return analytics.SalesChange{}, fmt.Errorf("気温を比べられません: %w", err)
	} else if ok {
		change.MeanTemp = analytics.TempShift(now, before)
	}
	return change, nil
}

// changeSales は、売上と客数を、店舗・カテゴリ・日の種類ごとに合計して、change に入れる。日の種類ごとの日数と売上も返す。
func (s *Sales) changeSales(ctx context.Context, change *analytics.SalesChange, span []any, store *int) ([]analytics.DaySales, error) {
	args := append(slices.Clone(span), store)

	days := map[analytics.DayKind]*analytics.DaySales{}
	var isNow bool
	var kind string
	var count int
	rows, err := s.pool.Query(ctx, changeDays+`SELECT is_now, kind, count(*)::int FROM d GROUP BY is_now, kind`, span...)
	if err != nil {
		return nil, fmt.Errorf("日数を数えられません: %w", err)
	}
	if _, err := pgx.ForEachRow(rows, []any{&isNow, &kind, &count}, func() error {
		day := days[analytics.DayKind(kind)]
		if day == nil {
			day = &analytics.DaySales{Kind: analytics.DayKind(kind)}
			days[day.Kind] = day
		}
		if isNow {
			day.Now = count
		} else {
			day.Before = count
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("日数を読めません: %w", err)
	}

	stores, categories := map[int]*analytics.ChangePart{}, map[int]*analytics.ChangePart{}
	var part, group analytics.ChangePart
	var amount int64
	rows, err = s.pool.Query(ctx, changeDays+`
		SELECT t.is_now, t.kind, st.store_id::int, st.store_name, c.category_id::int, c.category_name, sum(t.amount)::bigint
		FROM (SELECT d.is_now, d.kind, s.store_id, s.product_id, sum(s.sales_amount) AS amount
		      FROM sales_daily s JOIN d USING (day_date)
		      WHERE $5::int IS NULL OR s.store_id = $5
		      GROUP BY d.is_now, d.kind, s.store_id, s.product_id) t
		JOIN stores st USING (store_id) JOIN products p USING (product_id) JOIN categories c USING (category_id)
		GROUP BY t.is_now, t.kind, st.store_id, st.store_name, c.category_id, c.category_name`, args...)
	if err != nil {
		return nil, fmt.Errorf("売上の差を集計できません: %w", err)
	}
	if _, err := pgx.ForEachRow(rows, []any{&isNow, &kind, &part.ID, &part.Name, &group.ID, &group.Name, &amount}, func() error {
		addPart(stores, part, isNow, amount)
		addPart(categories, group, isNow, amount)
		if isNow {
			change.Now.Sales += amount
		} else {
			change.Before.Sales += amount
			days[analytics.DayKind(kind)].SalesBefore += amount
		}
		return nil
	}); err != nil {
		return nil, fmt.Errorf("売上の差を読めません: %w", err)
	}
	if store == nil {
		change.Stores = analytics.LargestChanges(listParts(stores), analytics.ChangeParts)
	}
	change.Categories = analytics.LargestChanges(listParts(categories), analytics.ChangeParts)

	err = s.pool.QueryRow(ctx, changeDays+`
		SELECT coalesce(sum(customers) FILTER (WHERE is_now), 0)::bigint, coalesce(sum(customers) FILTER (WHERE NOT is_now), 0)::bigint
		FROM store_daily JOIN d USING (day_date) WHERE $5::int IS NULL OR store_id = $5`, args...).Scan(&change.Now.Customers, &change.Before.Customers)
	if err != nil {
		return nil, fmt.Errorf("客数を集計できません: %w", err)
	}

	var list []analytics.DaySales
	for _, kind := range []analytics.DayKind{analytics.Weekend, analytics.Holiday, analytics.Weekday} {
		if day := days[kind]; day != nil {
			list = append(list, *day)
		}
	}
	return list, nil
}

// addPart は、parts の named の、今か前の売上に、amount を足す。
func addPart(parts map[int]*analytics.ChangePart, named analytics.ChangePart, isNow bool, amount int64) {
	part := parts[named.ID]
	if part == nil {
		part = &analytics.ChangePart{ID: named.ID, Name: named.Name}
		parts[named.ID] = part
	}
	if isNow {
		part.Now += amount
	} else {
		part.Before += amount
	}
}

// listParts は、parts を番号の順に並べる。
func listParts(parts map[int]*analytics.ChangePart) []analytics.ChangePart {
	list := make([]analytics.ChangePart, 0, len(parts))
	for _, part := range parts {
		list = append(list, *part)
	}
	slices.SortFunc(list, func(a, b analytics.ChangePart) int { return cmp.Compare(a.ID, b.ID) })
	return list
}

// nowAndBefore は、今と前の 2 つの数を返す SQL を流す。どちらかがなければ ok が false。
func (s *Sales) nowAndBefore(ctx context.Context, sql string, args ...any) (now, before float64, ok bool, err error) {
	var a, b *float64
	if err := s.pool.QueryRow(ctx, sql, args...).Scan(&a, &b); err != nil {
		return 0, 0, false, err
	}
	if a == nil || b == nil {
		return 0, 0, false, nil
	}
	return *a, *b, true, nil
}
