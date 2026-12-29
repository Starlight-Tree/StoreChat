package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/analytics/postgres"
)

// withPartialMonth は、withAggregates に、12 日まで進んだ 2026-12 と、前の年の 2025-12（月のまるごと）を足した DB を作る。
//
//	2026-12（1〜12 日） 新宿店: 売上 900・客数 9。渋谷店: 売上 800・客数 8
//	2025-12（1〜12 日） 新宿店: 売上 600・客数 6。渋谷店: 売上 1,000・客数 10
//	2025-12（まるごと）  新宿店: 売上 3,600・客数 36。渋谷店: 売上 2,000・客数 20
func withPartialMonth(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := withAggregates(t)
	exec(t, pool, `
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday)
		SELECT day::date, extract(isodow FROM day), false, false FROM unnest(ARRAY[
		  '2025-12-01', '2025-12-12', '2025-12-13', '2025-12-31', '2026-12-01', '2026-12-12']::timestamp[]) AS day;

		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES
		  ('2025-12-01', 1, 101, 2, 200, 400), ('2025-12-12', 1, 101, 1, 200, 200),
		  ('2025-12-13', 1, 101, 5, 200, 1000), ('2025-12-31', 1, 101, 10, 200, 2000),
		  ('2025-12-01', 2, 101, 5, 200, 1000), ('2025-12-31', 2, 101, 5, 200, 1000),
		  ('2026-12-01', 1, 101, 3, 200, 600), ('2026-12-12', 1, 102, 2, 150, 300),
		  ('2026-12-12', 2, 101, 4, 200, 800);
		INSERT INTO store_daily (day_date, store_id, customers) VALUES
		  ('2025-12-01', 1, 2), ('2025-12-12', 1, 4), ('2025-12-13', 1, 10), ('2025-12-31', 1, 20),
		  ('2025-12-01', 2, 10), ('2025-12-31', 2, 10),
		  ('2026-12-01', 1, 5), ('2026-12-12', 1, 4), ('2026-12-12', 2, 8);

		INSERT INTO agg_store_month (year_month, store_id, sales_amount, units, customers, month_end_stock, received,
		  stockout_item_days, item_days, stock_day_sum, stock_days, visits, visiting_members, repeat_members, member_amount) VALUES
		  ('2026-12-01', 1, 900, 5, 9, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0),
		  ('2026-12-01', 2, 800, 4, 8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0),
		  ('2025-12-01', 1, 3600, 18, 36, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0),
		  ('2025-12-01', 2, 2000, 10, 20, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0);`)
	return pool
}

func monthlyReport(t *testing.T, ctx context.Context, pool *pgxpool.Pool, month *time.Time, store *int) analytics.MonthlyReport {
	t.Helper()
	report, err := postgres.NewSales(pool).MonthlyReport(ctx, month, store)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func expectPeriods(t *testing.T, report analytics.MonthlyReport, from, to, beforeFrom, beforeTo string) {
	t.Helper()
	got := [4]string{report.From.Format(time.DateOnly), report.To.Format(time.DateOnly), report.CompareFrom.Format(time.DateOnly), report.CompareTo.Format(time.DateOnly)}
	if want := [4]string{from, to, beforeFrom, beforeTo}; got != want {
		t.Errorf("%s の期間: %v（期待は %v）", report.Month.Format("2006-01"), got, want)
	}
}

func expectLastYear(t *testing.T, name string, figures analytics.Figures, sales, customers int64) {
	t.Helper()
	if figures.LastYear == nil || figures.LastYear.Sales != sales || figures.LastYear.Customers != customers {
		t.Errorf("%s の前の年: %+v（期待は、売上 %d・客数 %d）", name, figures.LastYear, sales, customers)
	}
}

// T-729: データが 12 日までの月は、前の年の 12 日までと比べる（docs/adr/0088-month-to-date.md）
func TestMonthlyPartialMonthIsComparedToTheSameDays(t *testing.T) {
	pool := withPartialMonth(t)
	report := monthlyReport(t, context.Background(), pool, nil, nil)
	expectMonth(t, report.Month, "2026-12")
	expectPeriods(t, report, "2026-12-01", "2026-12-12", "2025-12-01", "2025-12-12")

	// 今の年の数は、集計テーブルのまま
	if report.Total.Sales != 1700 || report.Total.Customers != 17 {
		t.Errorf("合計: %+v", report.Total.Sums)
	}
	expectLastYear(t, "新宿店", report.Stores[0].Figures, 600, 6)
	expectLastYear(t, "渋谷店", report.Stores[1].Figures, 1000, 10)
	expectLastYear(t, "合計", report.Total, 1600, 16)
	expectLastYear(t, "関東", report.Regions[0].Figures, 1600, 16)
	expectValue(t, "新宿店の売上の前年比", report.Stores[0].SalesGrowth(), 1.5)
	expectValue(t, "渋谷店の客数の前年比", report.Stores[1].CustomersGrowth(), 0.8)

	// 推移は、最後の点だけが同じ日まで。前の月は、まるごとの月（集計テーブル）どうし
	last, before := report.Trend[11], report.Trend[10]
	if last.Sales != 1700 || last.SalesLastYear == nil || *last.SalesLastYear != 1600 || last.CustomersLastYear == nil || *last.CustomersLastYear != 16 {
		t.Errorf("2026-12 の推移: %+v", last)
	}
	if before.Sales != 2700 || before.SalesLastYear == nil || *before.SalesLastYear != 600 {
		t.Errorf("2026-11 の推移: %+v", before)
	}
}

// T-729: 最後の日までそろった月は、まるごとの月と比べる
func TestMonthlyWholeMonthIsComparedToTheWholeMonth(t *testing.T) {
	report := monthlyReport(t, context.Background(), withPartialMonth(t), monthOf("2026-11"), nil)
	expectPeriods(t, report, "2026-11-01", "2026-11-30", "2025-11-01", "2025-11-30")
	// 2025-11 の日ごとの記録はない。集計テーブルの 600 と比べている
	expectLastYear(t, "合計", report.Total, 600, 6)
}

// T-729: 店舗を選んだときと、店長には、その店舗だけの数
func TestMonthlyPartialMonthOfOneStore(t *testing.T) {
	pool := withPartialMonth(t)
	chosen := monthlyReport(t, context.Background(), pool, nil, new(2))
	expectLastYear(t, "渋谷店を選んだときの合計", chosen.Total, 1000, 10)
	manager := monthlyReport(t, access.Limit(context.Background(), access.Store{ID: 1, Name: "新宿店"}), pool, nil, nil)
	expectLastYear(t, "新宿店の店長の合計", manager.Total, 600, 6)
	if last := manager.Trend[11]; last.SalesLastYear == nil || *last.SalesLastYear != 600 {
		t.Errorf("新宿店の店長の推移: %+v", last)
	}
}

// T-730: 店舗ごとの前年比は、同じ月を店舗別・前年比で聞いたチャットの集計と、同じ数になる
func TestMonthlyPartialMonthMatchesTheChat(t *testing.T) {
	pool := withPartialMonth(t)
	report := monthlyReport(t, context.Background(), pool, nil, nil)
	answer := total(t, postgres.NewSales(pool), analytics.Query{
		GroupBy: []analytics.Dimension{analytics.Store}, From: day("2026-12-01"), To: day("2026-12-31"), Compare: analytics.PreviousYear,
	})
	if !answer.To.Equal(report.To) || !answer.CompareFrom.Equal(report.CompareFrom) || !answer.CompareTo.Equal(report.CompareTo) {
		t.Errorf("期間: チャットは %s まで・前の年は %s〜%s", answer.To.Format(time.DateOnly), answer.CompareFrom.Format(time.DateOnly), answer.CompareTo.Format(time.DateOnly))
	}
	if len(answer.Rows) != len(report.Stores) {
		t.Fatalf("店舗の数: チャット %d・集計 %d", len(answer.Rows), len(report.Stores))
	}
	for i, row := range answer.Rows {
		store := report.Stores[i]
		if row.StoreID != store.StoreID || row.SalesAmount != store.Sales || row.Ratio == nil {
			t.Fatalf("%s: チャット %+v・集計 %+v", store.StoreName, row, store.Sums)
		}
		expectValue(t, store.StoreName+"の前年比", store.SalesGrowth(), *row.Ratio)
	}
}

// T-731: 前の年の同じ日までに記録のない店舗は、比べる数に入れない（そのあとの日に記録があっても）
func TestMonthlyPartialMonthWithoutRecordsLastYear(t *testing.T) {
	pool := withPartialMonth(t)
	exec(t, pool, `
		DELETE FROM sales_daily WHERE store_id = 2 AND day_date = '2025-12-01';
		DELETE FROM store_daily WHERE store_id = 2 AND day_date = '2025-12-01';`)
	report := monthlyReport(t, context.Background(), pool, nil, nil)
	if shibuya := report.Stores[1]; shibuya.LastYear != nil {
		t.Errorf("渋谷店の前の年は「ない」はず: %+v", shibuya.LastYear)
	}
	expectLastYear(t, "合計", report.Total, 600, 6)
}
