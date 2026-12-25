package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/analytics/postgres"
	"storechat/internal/dbtest"
)

// withAggregates は、既知のデータ（新宿店・渋谷店。商品 101・102 は飲料）に、集計テーブルの行を足した DB を作る。
// 集計テーブルは、BigQuery から戻した結果。ここでは値を直接入れる。
//
//	2026-11 新宿店: 売上 900・客数 9。渋谷店: 売上 1,800・客数 12。前の年（2025-11）は新宿店だけ、売上 600・客数 6
//	2026-10 は、新宿店 1,400・渋谷店 1,200
//	商品（全店）: 101 が 1,500（A）、102 が 900（B）、103（食品）が 300（C）。新宿店だけでは 101 が 600、102 が 300
func withAggregates(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.WithFixture(t)
	exec(t, pool, `
		INSERT INTO categories (category_id, category_name) VALUES (2, '食品');
		INSERT INTO products (product_id, product_name, category_id, base_price) VALUES (103, 'パン', 2, 300);

		INSERT INTO agg_store_month (year_month, store_id, sales_amount, units, customers, month_end_stock, received,
		  stockout_item_days, item_days, stock_day_sum, stock_days, visits, visiting_members, repeat_members, member_amount) VALUES
		  ('2026-11-01', 1, 900, 5, 9, 5, 10, 1, 4, 30, 2, 6, 3, 2, 450),
		  ('2026-11-01', 2, 1800, 9, 12, 6, 4, 1, 2, 36, 2, 4, 2, 1, 600),
		  ('2026-10-01', 1, 1400, 7, 8, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0),
		  ('2026-10-01', 2, 1200, 8, 6, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0),
		  ('2025-11-01', 1, 600, 3, 6, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0);

		INSERT INTO agg_store_hour_month (year_month, store_id, hour, sales_amount) VALUES
		  ('2026-11-01', 1, 8, 50), ('2026-11-01', 1, 9, 100), ('2026-11-01', 2, 9, 200);

		INSERT INTO agg_product_month (year_month, product_id, sales_amount, units, stockout_days, item_days, sales_rank, cumulative_sales, abc_class) VALUES
		  ('2026-11-01', 101, 1500, 8, 1, 4, 1, 1500, 'A'),
		  ('2026-11-01', 102, 900, 5, 0, 4, 2, 2400, 'B'),
		  ('2026-11-01', 103, 300, 1, 1, 4, 3, 2700, 'C');
		INSERT INTO agg_store_product_month (year_month, store_id, product_id, sales_amount, units, stockout_days, item_days, sales_rank, cumulative_sales, abc_class) VALUES
		  ('2026-11-01', 1, 101, 600, 3, 1, 2, 1, 600, 'A'),
		  ('2026-11-01', 1, 102, 300, 2, 0, 2, 2, 900, 'B');`)
	return pool
}

func monthOf(value string) *time.Time {
	month, err := time.Parse("2006-01", value)
	if err != nil {
		panic(err)
	}
	return &month
}

//go:fix inline
func intPtr(n int) *int { return new(n) }

// T-274
func TestMonthlyReadsStoreFigures(t *testing.T) {
	sales := postgres.NewSales(withAggregates(t))
	report, err := sales.MonthlyReport(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 月を省くと、集計テーブルにある最後の月。選べる月は新しい順
	expectMonth(t, report.Month, "2026-11")
	if len(report.Months) != 3 || report.Months[0].Format("2006-01") != "2026-11" || report.Months[2].Format("2006-01") != "2025-11" {
		t.Errorf("選べる月: %v", report.Months)
	}
	if report.Scope != nil || len(report.Choices) != 2 {
		t.Errorf("店舗の絞り込み・選べる店舗: %v・%v", report.Scope, report.Choices)
	}

	if len(report.Stores) != 2 || report.Stores[0].StoreName != "新宿店" || report.Stores[1].StoreName != "渋谷店" {
		t.Fatalf("店舗: %+v", report.Stores)
	}
	shinjuku, shibuya := report.Stores[0], report.Stores[1]
	if shinjuku.Sales != 900 || shinjuku.Customers != 9 || shinjuku.Units != 5 || shinjuku.MonthEndStock != 5 || shinjuku.Received != 10 ||
		shinjuku.StockoutItemDays != 1 || shinjuku.ItemDays != 4 || shinjuku.StockDaySum != 30 || shinjuku.StockDays != 2 ||
		shinjuku.Visits != 6 || shinjuku.VisitingMembers != 3 || shinjuku.RepeatMembers != 2 || shinjuku.MemberAmount != 450 {
		t.Errorf("新宿店: %+v", shinjuku.Sums)
	}
	// 前の年の同じ月があるのは新宿店だけ
	if shinjuku.LastYear == nil || shinjuku.LastYear.Sales != 600 || shinjuku.LastYear.Customers != 6 {
		t.Errorf("新宿店の前の年: %+v", shinjuku.LastYear)
	}
	expectValue(t, "新宿店の売上の前年比", shinjuku.SalesGrowth(), 1.5)
	if shibuya.LastYear != nil || shibuya.SalesGrowth() != nil {
		t.Errorf("渋谷店の前の年は、行がないので「ない」: %+v", shibuya.LastYear)
	}

	// 合計は、店舗の行を足したもの。前の年は、あるものだけ
	if report.Total.Sales != 2700 || report.Total.Customers != 21 || report.Total.StockDays != 2 {
		t.Errorf("合計: %+v", report.Total.Sums)
	}
	if report.Total.LastYear == nil || report.Total.LastYear.Sales != 600 {
		t.Errorf("合計の前の年: %+v", report.Total.LastYear)
	}
}

// T-274
func TestMonthlyForAnotherMonth(t *testing.T) {
	sales := postgres.NewSales(withAggregates(t))
	report, err := sales.MonthlyReport(context.Background(), monthOf("2026-10"), nil)
	if err != nil {
		t.Fatal(err)
	}
	expectMonth(t, report.Month, "2026-10")
	if report.Total.Sales != 2600 || report.Total.LastYear != nil {
		t.Errorf("2026-10 の合計: %+v・前の年 %+v", report.Total.Sums, report.Total.LastYear)
	}
}

// T-275
func TestMonthlyTrendAndHours(t *testing.T) {
	sales := postgres.NewSales(withAggregates(t))
	report, err := sales.MonthlyReport(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// 2025-12 から 2026-11 までの 12 か月。データのない月は 0
	if len(report.Trend) != 12 || report.Trend[0].Month.Format("2006-01") != "2025-12" || report.Trend[11].Month.Format("2006-01") != "2026-11" {
		t.Fatalf("月別: %+v", report.Trend)
	}
	last, before := report.Trend[11], report.Trend[10]
	if last.Sales != 2700 || last.SalesLastYear == nil || *last.SalesLastYear != 600 {
		t.Errorf("2026-11: %+v", last)
	}
	if before.Sales != 2600 || before.SalesLastYear != nil {
		t.Errorf("2026-10（前の年のデータはない）: %+v", before)
	}
	if report.Trend[0].Sales != 0 {
		t.Errorf("データのない月は 0: %+v", report.Trend[0])
	}

	// 時間帯別は、全店の合計で、時間の順
	if len(report.Hours) != 2 || report.Hours[0].Hour != 8 || report.Hours[0].Sales != 50 || report.Hours[1].Hour != 9 || report.Hours[1].Sales != 300 {
		t.Errorf("時間帯別: %+v", report.Hours)
	}
}

// T-291
func TestMonthlyTrendHasCustomers(t *testing.T) {
	sales := postgres.NewSales(withAggregates(t))
	report, err := sales.MonthlyReport(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Trend) != 12 {
		t.Fatalf("月別: %+v", report.Trend)
	}
	// 2026-11 は、新宿店 9 人 ＋ 渋谷店 12 人。前の年は、新宿店の 6 人だけ
	last, before := report.Trend[11], report.Trend[10]
	if last.Customers != 21 || last.CustomersLastYear == nil || *last.CustomersLastYear != 6 {
		t.Errorf("2026-11 の客数: %+v", last)
	}
	if before.Customers != 14 || before.CustomersLastYear != nil {
		t.Errorf("2026-10 の客数（前の年のデータはない）: %+v", before)
	}
	if report.Trend[0].Customers != 0 || report.Trend[0].CustomersLastYear != nil {
		t.Errorf("データのない月は 0: %+v", report.Trend[0])
	}

	// 店舗を選ぶと、その店舗だけ
	one, err := sales.MonthlyReport(context.Background(), nil, new(2))
	if err != nil {
		t.Fatal(err)
	}
	if got := one.Trend[11]; got.Customers != 12 || got.CustomersLastYear != nil {
		t.Errorf("渋谷店の 2026-11 の客数: %+v", got)
	}
}

// T-276
func TestMonthlyProductsComeFromTheRightTable(t *testing.T) {
	sales := postgres.NewSales(withAggregates(t))

	all, err := sales.MonthlyReport(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(all.Products) != 3 || all.Products[0].ProductName != "牛乳 1L" || all.Products[0].Sales != 1500 ||
		all.Products[0].Rank != 1 || all.Products[0].CumulativeSales != 1500 || all.Products[0].Class != "A" ||
		all.Products[0].CategoryName != "飲料" || all.Products[2].CategoryName != "食品" {
		t.Errorf("全店の商品: %+v", all.Products)
	}

	one, err := sales.MonthlyReport(context.Background(), nil, new(1))
	if err != nil {
		t.Fatal(err)
	}
	if len(one.Products) != 2 || one.Products[0].Sales != 600 || one.Products[1].Sales != 300 || one.Products[1].Class != "B" {
		t.Errorf("新宿店の商品: %+v", one.Products)
	}
}

// T-277
func TestMonthlyForAStoreManager(t *testing.T) {
	sales := postgres.NewSales(withAggregates(t))
	ctx := access.Limit(context.Background(), access.Store{ID: 1, Name: "新宿店"})

	report, err := sales.MonthlyReport(ctx, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Scope == nil || report.Scope.ID != 1 || len(report.Choices) != 1 || len(report.Stores) != 1 || report.Stores[0].StoreID != 1 {
		t.Errorf("担当の店舗だけのはず: %+v・%v・%+v", report.Scope, report.Choices, report.Stores)
	}
	if report.Total.Sales != 900 || len(report.Hours) != 2 || report.Hours[1].Sales != 100 || len(report.Products) != 2 {
		t.Errorf("合計・時間帯別・商品が、新宿店だけではありません: %+v・%+v・%d 件", report.Total.Sums, report.Hours, len(report.Products))
	}
	if last := report.Trend[11]; last.Sales != 900 {
		t.Errorf("月別が、新宿店だけではありません: %+v", last)
	}

	// 自分の店舗を指定するのは構わない。ほかの店舗は拒む
	if _, err := sales.MonthlyReport(ctx, nil, new(1)); err != nil {
		t.Errorf("担当の店舗の指定: %v", err)
	}
	if _, err := sales.MonthlyReport(ctx, nil, new(2)); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("担当でない店舗は、拒むはず: %v", err)
	}
}

// T-277
func TestHeadOfficeCanChooseAStore(t *testing.T) {
	sales := postgres.NewSales(withAggregates(t))
	report, err := sales.MonthlyReport(context.Background(), nil, new(2))
	if err != nil {
		t.Fatal(err)
	}
	if report.Scope == nil || report.Scope.ID != 2 || report.Scope.Name != "渋谷店" {
		t.Errorf("絞った店舗: %+v", report.Scope)
	}
	// 合計・表・月別は、渋谷店だけ。選べる店舗は、全店のまま
	if report.Total.Sales != 1800 || len(report.Stores) != 1 || report.Stores[0].StoreName != "渋谷店" || len(report.Choices) != 2 {
		t.Errorf("渋谷店を選んだとき: 合計 %+v・表 %+v・選べる店舗 %v", report.Total.Sums, report.Stores, report.Choices)
	}
	if report.Trend[11].Sales != 1800 {
		t.Errorf("月別: %+v", report.Trend[11])
	}
}

// T-278
func TestMonthlyWithoutAggregates(t *testing.T) {
	sales := postgres.NewSales(dbtest.WithFixture(t))
	if _, err := sales.MonthlyReport(context.Background(), nil, nil); !errors.Is(err, analytics.ErrNoAggregates) {
		t.Errorf("集計テーブルが空: %v", err)
	}
}

// T-278
func TestMonthlyRejectsUnknownMonthAndStore(t *testing.T) {
	sales := postgres.NewSales(withAggregates(t))
	if _, err := sales.MonthlyReport(context.Background(), monthOf("2026-09"), nil); !errors.Is(err, analytics.ErrInvalidQuery) {
		t.Errorf("集計のない月: %v", err)
	}
	if _, err := sales.MonthlyReport(context.Background(), nil, new(99)); !errors.Is(err, analytics.ErrInvalidQuery) {
		t.Errorf("ない店舗: %v", err)
	}
}

// T-293
func TestMonthlyRegionSubtotals(t *testing.T) {
	pool := withAggregates(t)
	// 関西の梅田店を足す。2026-11 は売上 500・客数 5 で、前の年の行はない
	exec(t, pool, `
		INSERT INTO regions (region_id, region_name) VALUES (2, '関西');
		INSERT INTO stores (store_id, store_name, region_id, location_type) VALUES (3, '梅田店', 2, 'station');
		INSERT INTO agg_store_month (year_month, store_id, sales_amount, units, customers, month_end_stock, received,
		  stockout_item_days, item_days, stock_day_sum, stock_days, visits, visiting_members, repeat_members, member_amount) VALUES
		  ('2026-11-01', 3, 500, 2, 5, 4, 1, 0, 2, 8, 2, 2, 2, 1, 100);`)
	sales := postgres.NewSales(pool)

	report, err := sales.MonthlyReport(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Regions) != 2 || report.Regions[0].RegionName != "関東" || report.Regions[1].RegionName != "関西" {
		t.Fatalf("地域: %+v", report.Regions)
	}
	kanto, kansai := report.Regions[0], report.Regions[1]
	// 関東は、新宿店 ＋ 渋谷店。割り算は、足してから
	if kanto.RegionID != 1 || kanto.Sales != 2700 || kanto.Customers != 21 || kanto.Units != 14 || kanto.Visits != 10 || kanto.StockDays != 2 {
		t.Errorf("関東: %+v", kanto.Sums)
	}
	expectValue(t, "関東の客単価", kanto.SpendPerCustomer(), 2700.0/21)
	// 前の年は、行がある店舗（新宿店）だけ
	if kanto.LastYear == nil || kanto.LastYear.Sales != 600 || kanto.LastYear.Customers != 6 {
		t.Errorf("関東の前の年: %+v", kanto.LastYear)
	}
	if kansai.RegionID != 2 || kansai.Sales != 500 || kansai.Customers != 5 || kansai.LastYear != nil || kansai.SalesGrowth() != nil {
		t.Errorf("関西: %+v・前の年 %+v", kansai.Sums, kansai.LastYear)
	}
	if report.Total.Sales != 3200 {
		t.Errorf("合計: %+v", report.Total.Sums)
	}

	// 店舗を選んだときは、地域の小計を返さない
	one, err := sales.MonthlyReport(context.Background(), nil, new(2))
	if err != nil {
		t.Fatal(err)
	}
	if len(one.Regions) != 0 {
		t.Errorf("店舗を選んだときの地域: %+v", one.Regions)
	}

	// 店長には、返さない（地域の値は、ほかの店舗の数を含む）
	manager, err := sales.MonthlyReport(access.Limit(context.Background(), access.Store{ID: 1, Name: "新宿店"}), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(manager.Regions) != 0 {
		t.Errorf("店長への地域: %+v", manager.Regions)
	}
}

// noRecords は、集計が全店舗に作る、記録のない月の行（全部 0）。
func noRecords(t *testing.T, pool *pgxpool.Pool, month string, store int) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO agg_store_month (year_month, store_id, sales_amount, units, customers, month_end_stock, received,
		  stockout_item_days, item_days, stock_day_sum, stock_days, visits, visiting_members, repeat_members, member_amount)
		VALUES ($1::text::date, $2, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0)
		ON CONFLICT (year_month, store_id) DO UPDATE SET sales_amount = 0, units = 0, customers = 0, month_end_stock = 0, received = 0,
		  stockout_item_days = 0, item_days = 0, stock_day_sum = 0, stock_days = 0, visits = 0, visiting_members = 0, repeat_members = 0, member_amount = 0`,
		month, store); err != nil {
		t.Fatal(err)
	}
}

// T-527: 前の年にまだ開いていない店舗には、前の年の値がない
func TestMonthlyStoreWithoutRecordsLastYear(t *testing.T) {
	pool := withAggregates(t)
	noRecords(t, pool, "2025-11-01", 2)
	report, err := postgres.NewSales(pool).MonthlyReport(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if shibuya := report.Stores[1]; shibuya.LastYear != nil {
		t.Errorf("渋谷店の前の年: %+v", shibuya.LastYear)
	}
	report, err = postgres.NewSales(pool).MonthlyReport(context.Background(), nil, new(2))
	if err != nil {
		t.Fatal(err)
	}
	if report.Total.LastYear != nil {
		t.Errorf("渋谷店だけの合計の前の年: %+v", report.Total.LastYear)
	}
	if last := report.Trend[11]; last.SalesLastYear != nil || last.CustomersLastYear != nil {
		t.Errorf("渋谷店の月別の前の年: %+v", last)
	}
}

// T-527: 今月の記録がない（閉店した）店舗の前の年の値は、合計にも地域の小計にも入らない
func TestMonthlyStoreWithoutRecordsThisMonth(t *testing.T) {
	pool := withAggregates(t)
	noRecords(t, pool, "2026-11-01", 1)
	report, err := postgres.NewSales(pool).MonthlyReport(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total.Sales != 1800 || report.Total.LastYear != nil {
		t.Errorf("合計: %+v・前の年 %+v", report.Total.Sums, report.Total.LastYear)
	}
	if len(report.Regions) != 1 || report.Regions[0].LastYear != nil {
		t.Errorf("地域: %+v", report.Regions)
	}
}
