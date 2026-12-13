package analytics_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"storechat/internal/domain/analytics"

	adapter "storechat/internal/analytics"
	"storechat/internal/dbtest"
)

var byStore = []analytics.Dimension{analytics.Store}

// expectCompared は、行の売上額・比べる期間の売上額・比（今 ÷ 前）を確かめる。
func expectCompared(t *testing.T, row analytics.Row, amount, previous int64, ratio float64) {
	t.Helper()
	if row.SalesAmount != amount {
		t.Errorf("%s の売上額: %d（期待は %d）", row.StoreName, row.SalesAmount, amount)
	}
	if row.CompareAmount == nil || *row.CompareAmount != previous {
		t.Errorf("%s の比べる売上額が違います（期待は %d）: %v", row.StoreName, previous, row.CompareAmount)
	}
	if row.Ratio == nil || math.Abs(*row.Ratio-ratio) > 1e-9 {
		t.Errorf("%s の比が違います（期待は %v）: %v", row.StoreName, ratio, row.Ratio)
	}
}

func expectDates(t *testing.T, from, to time.Time, wantFrom, wantTo string) {
	t.Helper()
	if from.Format(time.DateOnly) != wantFrom || to.Format(time.DateOnly) != wantTo {
		t.Errorf("期間: %s〜%s（期待は %s〜%s）", from.Format(time.DateOnly), to.Format(time.DateOnly), wantFrom, wantTo)
	}
}

// T-57
func TestComparisonWithThePreviousMonthAndYear(t *testing.T) {
	pool := dbtest.WithFixture(t)
	// 前の年の同じ月（2025 年 11 月）: 新宿 1,200 / 渋谷 600
	_, err := pool.Exec(context.Background(), `
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES ('2025-11-15', 6, false, false);
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES
		  ('2025-11-15', 1, 101, 6, 200, 1200),
		  ('2025-11-15', 2, 102, 4, 150, 600);`)
	if err != nil {
		t.Fatal(err)
	}
	sales := adapter.NewSales(pool)

	t.Run("前月比。期間を省くと、データの最終日の月", func(t *testing.T) {
		result := total(t, sales, analytics.Query{GroupBy: byStore, Compare: analytics.PreviousMonth})
		expectDates(t, result.From, result.To, "2026-11-01", "2026-11-30")
		expectDates(t, result.CompareFrom, result.CompareTo, "2026-10-01", "2026-10-31")
		if len(result.Rows) != 2 {
			t.Fatalf("行の数: %d", len(result.Rows))
		}
		expectCompared(t, result.Rows[0], 900, 1400, 900.0/1400)
		expectCompared(t, result.Rows[1], 1800, 1200, 1.5)
	})

	t.Run("前年同月比", func(t *testing.T) {
		result := total(t, sales, analytics.Query{GroupBy: byStore, Compare: analytics.PreviousYear})
		expectDates(t, result.CompareFrom, result.CompareTo, "2025-11-01", "2025-11-30")
		if len(result.Rows) != 2 {
			t.Fatalf("行の数: %d", len(result.Rows))
		}
		expectCompared(t, result.Rows[0], 900, 1200, 0.75)
		expectCompared(t, result.Rows[1], 1800, 600, 3)
	})

	t.Run("比べられない指定は実行しない", func(t *testing.T) {
		cases := map[string]analytics.Query{
			"一覧にない比べ方":     {GroupBy: byStore, Compare: "previous_week"},
			"月の切り口とは併用しない": {GroupBy: monthAndStore, Compare: analytics.PreviousMonth},
			"2 か月にまたがる期間":  {GroupBy: byStore, From: day("2026-10-01"), To: day("2026-11-30"), Compare: analytics.PreviousMonth},
		}
		for name, query := range cases {
			if _, err := sales.Total(context.Background(), query); !errors.Is(err, analytics.ErrInvalidQuery) {
				t.Errorf("%s: ErrInvalidQuery のはず: %v", name, err)
			}
		}
	})
}

// T-58
func TestRatioIsEmptyWithoutDataToCompare(t *testing.T) {
	sales := adapter.NewSales(dbtest.WithFixture(t))

	t.Run("前の年のデータがない", func(t *testing.T) {
		result := total(t, sales, analytics.Query{GroupBy: byStore, Compare: analytics.PreviousYear})
		if len(result.Rows) != 2 {
			t.Fatalf("行の数: %d", len(result.Rows))
		}
		for _, row := range result.Rows {
			if row.CompareAmount != nil || row.Ratio != nil {
				t.Errorf("%s: 空のはず: %v %v", row.StoreName, row.CompareAmount, row.Ratio)
			}
		}
	})

	t.Run("片方の店だけ、前の月のデータがある", func(t *testing.T) {
		// 8 月の売上があるのは、新宿店だけ
		result := total(t, sales, analytics.Query{
			GroupBy: byStore, From: day("2026-09-01"), To: day("2026-09-30"), Compare: analytics.PreviousMonth,
		})
		if len(result.Rows) != 2 {
			t.Fatalf("行の数: %d", len(result.Rows))
		}
		expectCompared(t, result.Rows[0], 2600, 20000, 0.13)
		if result.Rows[1].CompareAmount != nil || result.Rows[1].Ratio != nil {
			t.Errorf("渋谷店は空のはず: %+v", result.Rows[1])
		}
	})
}

// T-57 の境界: 月の途中からの期間は、同じ日付どうしを比べて、日数をそろえる
func TestPartOfAMonthIsComparedWithTheSameDays(t *testing.T) {
	sales := adapter.NewSales(dbtest.WithFixture(t))

	// 直近 4 週（11/3〜11/30 の 28 日）の前の月は、10/3〜10/30。10/31 まで広げない
	result := total(t, sales, analytics.Query{
		GroupBy: byStore, From: day("2026-11-03"), To: day("2026-11-30"), Compare: analytics.PreviousMonth,
	})
	expectDates(t, result.CompareFrom, result.CompareTo, "2026-10-03", "2026-10-30")
}
