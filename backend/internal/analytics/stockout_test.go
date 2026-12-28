package analytics_test

import (
	"reflect"
	"testing"
	"time"

	"storechat/internal/analytics"
)

// T-683: 理由は、入庫が届かなかった → いつもより速く売れた → 在庫に余裕がない の順に当てはめる。1.2 倍ちょうどは速い。
// 前の 4 週間に売れていない商品は、比べない（docs/adr/0081-ask-about-stockout-risk.md）
func TestReasonOf(t *testing.T) {
	for _, c := range []struct {
		name        string
		missed      int
		week, usual float64
		want        analytics.StockoutReason
	}{
		{"届かなかった", 61, 23, 28.7, analytics.MissedDelivery},
		{"届かず、速くも売れた", 10, 20, 10, analytics.MissedDelivery},
		{"ちょうど 1.2 倍", 0, 12, 10, analytics.SellingFast},
		{"1.2 倍に届かない", 0, 11.9, 10, analytics.LittleMargin},
		{"前の 4 週間に売れていない", 0, 3, 0, analytics.LittleMargin},
		{"いつもどおり", 0, 5, 5, analytics.LittleMargin},
	} {
		if got := analytics.ReasonOf(c.missed, c.week, c.usual); got != c.want {
			t.Errorf("%s: %q（期待は %q）", c.name, got, c.want)
		}
	}
}

func riskItem(store string, id int, category string, lost, orderBy, delivery int, reason analytics.StockoutReason) analytics.StockoutItem {
	december := func(day int) time.Time { return time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC) }
	return analytics.StockoutItem{
		ReorderRow: analytics.ReorderRow{StoreID: id, StoreName: store, LostSales: lost, NextOrderableDelivery: december(delivery)},
		Category:   category, OrderBy: december(orderBy), Reason: reason,
	}
}

// T-683 T-685 T-684: 理由・店舗・期限に分けた件数は、どれも、足すと全部の件数になる。
// 理由は決まった順で、例は機会ロスのいちばん大きい 1 件。店舗は件数の多い順（同じなら機会ロスの大きい順）。期限は早い順
func TestStockoutReportCounts(t *testing.T) {
	report := analytics.StockoutRiskReport{Items: []analytics.StockoutItem{ // 機会ロスの大きい順
		riskItem("難波店", 5, "日用品", 900, 2, 3, analytics.MissedDelivery),
		riskItem("梅田店", 4, "菓子", 500, 1, 2, analytics.LittleMargin),
		riskItem("梅田店", 4, "日用品", 300, 2, 3, analytics.MissedDelivery),
		riskItem("渋谷店", 2, "乳製品", 200, 1, 3, analytics.LittleMargin),
		riskItem("梅田店", 4, "菓子", 0, 1, 2, analytics.LittleMargin),
	}}

	reasons := report.Reasons()
	if len(reasons) != 2 || reasons[0].Reason != analytics.MissedDelivery || reasons[0].Count != 2 || reasons[0].Example.LostSales != 900 ||
		reasons[1].Reason != analytics.LittleMargin || reasons[1].Count != 3 || reasons[1].Example.LostSales != 500 {
		t.Errorf("理由: %+v", reasons)
	}
	if got, want := report.Stores(), []analytics.StockoutStore{{ID: 4, Name: "梅田店", Count: 3, LostSales: 800}, {ID: 5, Name: "難波店", Count: 1, LostSales: 900}, {ID: 2, Name: "渋谷店", Count: 1, LostSales: 200}}; !reflect.DeepEqual(got, want) {
		t.Errorf("店舗: %+v（期待は %+v）", got, want)
	}
	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }
	want := []analytics.StockoutDeadline{
		{OrderBy: day(1), Deliveries: []time.Time{day(2), day(3)}, Count: 3, LostSales: 700, Categories: []analytics.CategoryCount{{Name: "菓子", Count: 2}, {Name: "乳製品", Count: 1}}},
		{OrderBy: day(2), Deliveries: []time.Time{day(3)}, Count: 2, LostSales: 1200, Categories: []analytics.CategoryCount{{Name: "日用品", Count: 2}}},
	}
	if got := report.Deadlines(); !reflect.DeepEqual(got, want) {
		t.Errorf("期限:\n得た %+v\n期待 %+v", got, want)
	}
}

// T-714: 切れる日は、届く予定を足しながら、予測を 1 日ずつ引いて、在庫が 0 以下になる最初の日。切れなければ無い（docs/adr/0084-verified-questions.md）
func TestRunsOutOn(t *testing.T) {
	december := func(day int) time.Time { return time.Date(2026, 12, day, 0, 0, 0, 0, time.UTC) }
	for _, c := range []struct {
		name     string
		stock    int
		arrivals []int
		want     time.Time
	}{
		{"届く前に切れる", 20, []int{0, 116, 0}, december(1)},
		{"届いても切れる", 40, []int{0, 20, 0}, december(2)},
		{"届いたあと、最後の日に切れる", 40, []int{0, 60, 0}, december(3)},
		{"切れない", 40, []int{0, 116, 0}, time.Time{}},
	} {
		item := analytics.StockoutItem{ReorderRow: analytics.ReorderRow{Stock: c.stock, Arrivals: c.arrivals, Forecast: []float64{30, 30, 40}, NextOrderableDelivery: december(4)}}
		if got := item.RunsOutOn(); !got.Equal(c.want) {
			t.Errorf("%s: %v（期待は %v）", c.name, got, c.want)
		}
	}
}
