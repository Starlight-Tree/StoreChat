package postgres_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/analytics/postgres"
	"storechat/internal/dbtest"
)

// withLastYear は、既知のデータ（2026-11 は 11-30 の月曜に、新宿店 900・渋谷店 1,800）に、前の年の 11 月と、菓子・客数・欠品・気温を足した DB を作る。
//
//	2025-11: 土日（11-01・11-02）に、新宿店 飲料 1,000 ずつ・渋谷店 飲料 2,000。平日（11-04）に、新宿店 飲料 400・菓子 600。合計 5,000
//	2026-11: 11-28（土）に、新宿店 菓子 300 を足す。合計 3,000
//	客数: 前は 20（新宿店 12・渋谷店 8）、今は 10（新宿店 6・渋谷店 4）
//	欠品率: 2/8 → 3/8。気温: 13.0℃ → 13.4℃
func withLastYear(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.WithFixture(t)
	exec(t, pool, `
		INSERT INTO categories (category_id, category_name) VALUES (2, '菓子');
		INSERT INTO products (product_id, product_name, category_id, base_price) VALUES (201, 'クッキー', 2, 300);
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES
		  ('2025-11-01', 6, false, false), ('2025-11-02', 7, false, false), ('2025-11-04', 2, false, false), ('2026-11-28', 6, false, false);
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES
		  ('2025-11-01', 1, 101, 5, 200, 1000), ('2025-11-02', 1, 101, 5, 200, 1000), ('2025-11-01', 2, 101, 10, 200, 2000),
		  ('2025-11-04', 1, 101, 2, 200, 400), ('2025-11-04', 1, 201, 2, 300, 600), ('2026-11-28', 1, 201, 1, 300, 300);
		INSERT INTO store_daily (day_date, store_id, customers) VALUES
		  ('2025-11-01', 1, 12), ('2025-11-01', 2, 8), ('2026-11-28', 1, 2), ('2026-11-30', 1, 4), ('2026-11-30', 2, 4);
		INSERT INTO agg_store_month (year_month, store_id, sales_amount, units, customers, month_end_stock, received,
		  stockout_item_days, item_days, stock_day_sum, stock_days, visits, visiting_members, repeat_members, member_amount) VALUES
		  ('2025-11-01', 1, 0, 0, 0, 0, 0, 1, 4, 0, 0, 0, 0, 0, 0), ('2025-11-01', 2, 0, 0, 0, 0, 0, 1, 4, 0, 0, 0, 0, 0, 0),
		  ('2026-11-01', 1, 0, 0, 0, 0, 0, 1, 4, 0, 0, 0, 0, 0, 0), ('2026-11-01', 2, 0, 0, 0, 0, 0, 2, 4, 0, 0, 0, 0, 0, 0);
		INSERT INTO weather_daily (day_date, region_id, mean_temp_tenths, normal_temp_tenths) VALUES
		  ('2025-11-01', 1, 120, 130), ('2025-11-02', 1, 140, 130), ('2026-11-28', 1, 134, 130);`)
	return pool
}

// T-673: 差を、客数・客単価・店舗・カテゴリ・暦に分け、欠品率と気温の今と前も返す（docs/adr/0080-why-sales-changed.md）
func TestSalesChangeBreaksDownTheDifference(t *testing.T) {
	sales := postgres.NewSales(withLastYear(t))
	got, err := sales.SalesChange(context.Background(), analytics.ChangeQuery{Compare: analytics.PreviousYear})
	if err != nil {
		t.Fatal(err)
	}
	want := analytics.SalesChange{
		From: date("2026-11-01"), To: date("2026-11-30"), CompareFrom: date("2025-11-01"), CompareTo: date("2025-11-30"), Compare: analytics.PreviousYear,
		Now: analytics.Traffic{Sales: 3000, Customers: 10}, Before: analytics.Traffic{Sales: 5000, Customers: 20},
		Split:        &analytics.Split{Customers: -2500, Spend: 500},
		Stores:       []analytics.ChangePart{{ID: 1, Name: "新宿店", Now: 1200, Before: 3000}, {ID: 2, Name: "渋谷店", Now: 1800, Before: 2000}},
		Categories:   []analytics.ChangePart{{ID: 1, Name: "飲料", Now: 2700, Before: 4400}, {ID: 2, Name: "菓子", Now: 300, Before: 600}},
		Calendar:     &analytics.DayChange{Effect: -2000, Days: []analytics.DayCount{{Kind: analytics.Weekend, Now: 1, Before: 2}}},
		StockoutRate: &analytics.Shift{Now: 0.375, Before: 0.25, Moved: true},
		MeanTemp:     &analytics.Shift{Now: 13.4, Before: 13, Moved: false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("得た:\n%+v\n期待:\n%+v", got, want)
	}
	// 差は、売上の集計の、前の年との差と同じ（N-01）
	from, to := date("2026-11-01"), date("2026-11-30")
	total, err := sales.Total(context.Background(), analytics.Query{GroupBy: []analytics.Dimension{analytics.Store}, From: &from, To: &to, Compare: analytics.PreviousYear})
	if err != nil {
		t.Fatal(err)
	}
	var diff int64
	for _, row := range total.Rows {
		diff += row.SalesAmount - *row.CompareAmount
	}
	if diff != got.Now.Sales-got.Before.Sales {
		t.Errorf("売上の集計の差は %d、内訳の差は %d", diff, got.Now.Sales-got.Before.Sales)
	}
}

// T-673: 前の月と比べる。月を指定できる
func TestSalesChangeFromThePreviousMonth(t *testing.T) {
	october := date("2026-10-01")
	got, err := postgres.NewSales(withLastYear(t)).SalesChange(context.Background(), analytics.ChangeQuery{Month: &october, Compare: analytics.PreviousMonth})
	if err != nil {
		t.Fatal(err)
	}
	if !got.From.Equal(october) || !got.To.Equal(date("2026-10-31")) || !got.CompareFrom.Equal(date("2026-09-01")) || !got.CompareTo.Equal(date("2026-09-30")) ||
		got.Now.Sales != 2600 || got.Before.Sales != 3600 {
		t.Errorf("得た: %+v", got)
	}
	// 客数も、欠品も、気温も無い月。分けられないものは、出さない
	if got.Split != nil || got.StockoutRate != nil || got.MeanTemp != nil {
		t.Errorf("無いはずの数がある: %+v", got)
	}
}

// T-674: 店舗を指定したときと店長は、その店舗だけで計算し、店舗の内訳を返さない。店長は、ほかの店舗を指定できない
func TestSalesChangeOfOneStore(t *testing.T) {
	sales := postgres.NewSales(withLastYear(t))
	one, two := 1, 2
	shinjuku := access.Limit(context.Background(), access.Store{ID: 1, Name: "新宿店"})
	for name, call := range map[string]func() (analytics.SalesChange, error){
		"店舗の指定": func() (analytics.SalesChange, error) {
			return sales.SalesChange(context.Background(), analytics.ChangeQuery{Store: &one, Compare: analytics.PreviousYear})
		},
		"店長": func() (analytics.SalesChange, error) {
			return sales.SalesChange(shinjuku, analytics.ChangeQuery{Compare: analytics.PreviousYear})
		},
	} {
		got, err := call()
		if err != nil {
			t.Fatal(err)
		}
		if got.Now != (analytics.Traffic{Sales: 1200, Customers: 6}) || got.Before != (analytics.Traffic{Sales: 3000, Customers: 12}) || got.Stores != nil || got.StockoutRate.Now != 0.25 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	if _, err := sales.SalesChange(shinjuku, analytics.ChangeQuery{Store: &two, Compare: analytics.PreviousYear}); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("店長がほかの店舗を指定できた: %v", err)
	}
}

// T-676: 比べる期間のデータが無ければ、ErrNoComparison
func TestSalesChangeNeedsThePeriodToCompare(t *testing.T) {
	_, err := postgres.NewSales(dbtest.WithFixture(t)).SalesChange(context.Background(), analytics.ChangeQuery{Compare: analytics.PreviousYear})
	if !errors.Is(err, analytics.ErrNoComparison) {
		t.Errorf("得た誤り: %v", err)
	}
}
