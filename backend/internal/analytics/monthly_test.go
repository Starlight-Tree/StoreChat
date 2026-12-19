package analytics_test

import (
	"math"
	"testing"

	"storechat/internal/analytics"
)

func expectRatio(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > 1e-9 {
		t.Errorf("%s: %v（期待は %v）", name, got, want)
	}
}

func expectNone(t *testing.T, name string, got *float64) {
	t.Helper()
	if got != nil {
		t.Errorf("%s: 「ない」のはずが %v", name, *got)
	}
}

// 新宿店と渋谷店の、ある月の集計。足し算できる数だけ
var (
	shinjuku = analytics.Sums{
		Sales: 1000, Units: 450, Customers: 10,
		MonthEndStock: 90, Received: 500, StockoutItemDays: 3, ItemDays: 30, StockDaySum: 300, StockDays: 3,
		Visits: 20, VisitingMembers: 8, RepeatMembers: 4, MemberAmount: 500,
	}
	shibuya = analytics.Sums{
		Sales: 3000, Units: 150, Customers: 20,
		MonthEndStock: 40, Received: 100, StockoutItemDays: 1, ItemDays: 30, StockDaySum: 150, StockDays: 3,
		Visits: 30, VisitingMembers: 12, RepeatMembers: 3, MemberAmount: 1500,
	}
)

// T-271
func TestMetricsAreDividedWhenRead(t *testing.T) {
	expectRatio(t, "客単価", shinjuku.SpendPerCustomer(), 100)
	expectRatio(t, "欠品率", shinjuku.StockoutRate(), 0.1)
	// 日ごとの在庫の平均は 300 ÷ 3 = 100。販売数 450 ÷ 100
	expectRatio(t, "在庫回転率", shinjuku.Turnover(), 4.5)
	expectRatio(t, "リピート率", shinjuku.RepeatRate(), 0.5)
	expectRatio(t, "1 回あたりの購入額", shinjuku.AmountPerVisit(), 25)
	expectRatio(t, "会員の売上の割合", shinjuku.MemberShare(), 0.5)
}

// T-271
func TestTotalIsSummedThenDivided(t *testing.T) {
	total := shinjuku.Plus(shibuya)
	if total.Sales != 4000 || total.Customers != 30 || total.StockDays != 3 {
		t.Fatalf("合計: %+v", total)
	}
	// 店舗の比（100 と 150）の平均 125 ではなく、足してから割った値
	expectRatio(t, "客単価", total.SpendPerCustomer(), 4000.0/30)
	expectRatio(t, "欠品率", total.StockoutRate(), 4.0/60)
	expectRatio(t, "在庫回転率", total.Turnover(), 600.0/150)
	expectRatio(t, "リピート率", total.RepeatRate(), 7.0/20)
	expectRatio(t, "1 回あたりの購入額", total.AmountPerVisit(), 2000.0/50)
	expectRatio(t, "会員の売上の割合", total.MemberShare(), 0.5)
}

// T-271
func TestMetricsAreNoneWhenDividingByZero(t *testing.T) {
	var empty analytics.Sums
	expectNone(t, "客単価", empty.SpendPerCustomer())
	expectNone(t, "欠品率", empty.StockoutRate())
	expectNone(t, "在庫回転率", empty.Turnover())
	expectNone(t, "リピート率", empty.RepeatRate())
	expectNone(t, "1 回あたりの購入額", empty.AmountPerVisit())
	expectNone(t, "会員の売上の割合", empty.MemberShare())
	// 在庫が 0 の月は、回転率を出さない
	expectNone(t, "在庫 0 の回転率", analytics.Sums{Units: 5, StockDays: 3}.Turnover())
}

// T-272
func TestGrowthIsRatioToLastYear(t *testing.T) {
	now := analytics.Sums{Sales: 110, Customers: 55}
	figures := analytics.Figures{Sums: now, LastYear: &analytics.Sums{Sales: 100, Customers: 50}}
	expectRatio(t, "売上の前年比", figures.SalesGrowth(), 1.1)
	expectRatio(t, "客数の前年比", figures.CustomersGrowth(), 1.1)
	// 客単価は 2 と 2
	expectRatio(t, "客単価の前年比", figures.SpendGrowth(), 1.0)

	for name, last := range map[string]*analytics.Sums{
		"前の年の行がない": nil,
		"前の年が 0":   {},
	} {
		figures := analytics.Figures{Sums: now, LastYear: last}
		expectNone(t, name+"（売上）", figures.SalesGrowth())
		expectNone(t, name+"（客数）", figures.CustomersGrowth())
		expectNone(t, name+"（客単価）", figures.SpendGrowth())
	}
}

// 商品 12 個。売上は 1,200 から 100 まで 100 刻み（合計 7,800）。順位・累計・ランクは、集計テーブルに入っている値
func products() []analytics.ProductMonth {
	var rows []analytics.ProductMonth
	var cumulative int64
	for rank := 1; rank <= 12; rank++ {
		sales := int64(13-rank) * 100
		cumulative += sales
		class := "C"
		switch {
		case rank <= 6:
			class = "A"
		case rank <= 9:
			class = "B"
		}
		rows = append(rows, analytics.ProductMonth{
			ProductID: rank, ProductName: "商品" + string(rune('A'+rank-1)),
			CategoryID: 1 + rank%2, CategoryName: []string{"偶数", "奇数"}[rank%2],
			Sales: sales, Units: sales / 10, ItemDays: 30, Rank: rank, CumulativeSales: cumulative, Class: class,
		})
	}
	// 欠品: 商品 3 が 5 日、商品 8 が 5 日、商品 1・2・4・5 が 1〜4 日、商品 6 が 1 日、残りは 0
	for id, days := range map[int]int64{3: 5, 8: 5, 1: 4, 2: 3, 4: 2, 5: 1, 6: 1} {
		rows[id-1].StockoutDays = days
	}
	return rows
}

// T-273
func TestSummarizeProducts(t *testing.T) {
	summary := analytics.Summarize(products())

	if summary.Products != 12 || summary.CategoryCount != 2 {
		t.Errorf("商品の数・カテゴリの数: %d・%d", summary.Products, summary.CategoryCount)
	}

	// ランクごとの商品の数と売上。A は 1,200〜700 の 6 つ（5,700）、B は 600〜400（1,500）、C は 300〜100（600）
	if len(summary.Classes) != 3 {
		t.Fatalf("ランク: %+v", summary.Classes)
	}
	for i, want := range []analytics.ClassSummary{{Class: "A", Products: 6, Sales: 5700}, {Class: "B", Products: 3, Sales: 1500}, {Class: "C", Products: 3, Sales: 600}} {
		if summary.Classes[i] != want {
			t.Errorf("ランク %s: %+v（期待は %+v）", want.Class, summary.Classes[i], want)
		}
	}

	// 上位 10 件。累計の割合は、累計 ÷ 全部の売上
	if len(summary.Top) != 10 || summary.Top[0].ProductName != "商品A" || summary.Top[9].Rank != 10 {
		t.Fatalf("上位: %+v", summary.Top)
	}
	expectRatio(t, "1 位の累計の割合", &summary.Top[0].CumulativeShare, 1200.0/7800)
	expectRatio(t, "2 位の累計の割合", &summary.Top[1].CumulativeShare, 2300.0/7800)

	// カテゴリ別の売上は、大きい順。偶数の順位（2・4・…）: 1100+900+700+500+300+100 = 3,600、奇数: 1200+1000+800+600+400+200 = 4,200
	if len(summary.Categories) != 2 || summary.Categories[0].CategoryName != "奇数" || summary.Categories[0].Sales != 4200 ||
		summary.Categories[1].CategoryName != "偶数" || summary.Categories[1].Sales != 3600 {
		t.Errorf("カテゴリ別: %+v", summary.Categories)
	}

	// 欠品は、日数の多い順（同じなら商品の番号の小さい順）に 5 件。0 日の商品は入らない
	var got []int
	for _, row := range summary.Stockouts {
		got = append(got, row.ProductID)
	}
	if len(got) != 5 || got[0] != 3 || got[1] != 8 || got[2] != 1 || got[3] != 2 || got[4] != 4 {
		t.Errorf("欠品の多い商品: %v", got)
	}
	if summary.Stockouts[0].Days != 5 || summary.Stockouts[0].ItemDays != 30 {
		t.Errorf("欠品の日数・のべ日数: %+v", summary.Stockouts[0])
	}
}

// T-273
func TestSummarizeNothing(t *testing.T) {
	summary := analytics.Summarize(nil)
	if summary.Products != 0 || len(summary.Top) != 0 || len(summary.Classes) != 3 || len(summary.Stockouts) != 0 {
		t.Errorf("商品がないとき: %+v", summary)
	}
}

// T-292
func TestTrendSpendIsDividedPerMonth(t *testing.T) {
	salesBefore, customersBefore := int64(600), int64(6)
	point := analytics.TrendPoint{Sales: 2700, Customers: 20, SalesLastYear: &salesBefore, CustomersLastYear: &customersBefore}
	expectRatio(t, "その月の客単価", point.Spend(), 135)
	expectRatio(t, "前の年の同じ月の客単価", point.SpendLastYear(), 100)

	// 客数が 0 の月と、前の年のデータがない月は「ない」
	expectNone(t, "客数が 0 の月", analytics.TrendPoint{Sales: 100}.Spend())
	expectNone(t, "前の年のデータがない月", analytics.TrendPoint{Sales: 2700, Customers: 20}.SpendLastYear())
	none := int64(0)
	expectNone(t, "前の年の客数が 0 の月", analytics.TrendPoint{SalesLastYear: &salesBefore, CustomersLastYear: &none}.SpendLastYear())
}
