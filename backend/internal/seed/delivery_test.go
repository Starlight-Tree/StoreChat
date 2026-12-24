package seed_test

import (
	"testing"
	"time"
)

// T-398: 入庫の予定（店舗 × カテゴリ × 曜日）が入り、在庫の入庫は、最初の日を除いて、全部その曜日にある（docs/adr/0052-stock-outlook.md）
func TestDeliverySchedulesMatchTheInventory(t *testing.T) {
	data := full()
	type key struct{ store, category, weekday int }
	scheduled := map[key]bool{}
	perPair := map[[2]int]int{}
	for _, s := range data.DeliverySchedules {
		if s.DayOfWeek < 1 || s.DayOfWeek > 7 {
			t.Fatalf("曜日が 1〜7 の外です: %+v", s)
		}
		k := key{s.StoreID, s.CategoryID, s.DayOfWeek}
		if scheduled[k] {
			t.Fatalf("同じ予定が 2 回あります: %+v", s)
		}
		scheduled[k] = true
		perPair[[2]int{s.StoreID, s.CategoryID}]++
	}
	// 店舗 10 × カテゴリ 6 の全部の組に、週 2〜3 回の予定がある
	if len(perPair) != len(data.Stores)*len(data.Categories) {
		t.Errorf("予定のある店舗 × カテゴリ: %d 組（欲しいのは %d 組）", len(perPair), len(data.Stores)*len(data.Categories))
	}
	for pair, n := range perPair {
		if n < 2 || n > 3 {
			t.Errorf("店舗 %d・カテゴリ %d の入庫は、週 %d 回（2〜3 回のはず）", pair[0], pair[1], n)
		}
	}

	category := map[int]int{}
	for _, p := range data.Products {
		category[p.ID] = p.CategoryID
	}
	weekday := map[time.Time]int{}
	for _, d := range data.Days {
		weekday[d.Date] = d.DayOfWeek
	}
	first := data.Days[0].Date // 最初の日は、予定にかかわらず、全部の商品を入庫する
	for _, row := range data.Inventory {
		if row.Received == 0 || row.Date.Equal(first) {
			continue
		}
		if !scheduled[key{row.StoreID, category[row.ProductID], weekday[row.Date]}] {
			t.Fatalf("予定のない曜日に入庫しています: %+v（曜日 %d）", row, weekday[row.Date])
		}
	}
}

// T-398・T-486: 予定と発注を足しても、入荷までの日数がすべて 1 日なら、今あるデータの件数と合計は、足す前と変わらない（乱数の並びを変えない。
// 乳製品を 2 日にした既定のデータは、数が変わる。docs/adr/0066-order-lead-time.md）
func TestAddingSchedulesKeepsTheGeneratedNumbers(t *testing.T) {
	data := oneDayLead()
	var units, amount, received, stockEnd, stockedOut int
	for _, s := range data.Sales {
		units += s.Units
		amount += s.Amount
	}
	for _, i := range data.Inventory {
		received += i.Received
		stockEnd += i.StockEnd
		if i.StockedOut {
			stockedOut++
		}
	}
	// 予定を足す前に測った値（ADR-0058 で、旬のずれと店の日ごとの揺れを足して測り直した。
	// ADR-0062 で、飲料の暑さへの反応を足して測り直した）
	want := map[string][2]int{
		"販売数":   {units, 16296034},
		"売上":    {amount, 4452256712},
		"入庫":    {received, 16327143},
		"期末在庫":  {stockEnd, 31406813},
		"欠品の日数": {stockedOut, 60215},
	}
	for name, v := range want {
		if v[0] != v[1] {
			t.Errorf("%s の合計: %d（足す前は %d）", name, v[0], v[1])
		}
	}
}
