package seed_test

import (
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"storechat/internal/seed"
)

// 全期間のデータ。作るのに時間がかかるので、テストで 1 回だけ作る
var full = sync.OnceValue(func() *seed.Dataset { return seed.Generate(seed.Default()) })

type storeDay struct {
	date    time.Time
	storeID int
}

// T-01
func TestSameSeedGivesSameData(t *testing.T) {
	config := seed.Default()
	config.To = config.From.AddDate(0, 0, 59)
	config.Members = 500

	first := seed.Generate(config)
	if !reflect.DeepEqual(first, seed.Generate(config)) {
		t.Fatal("同じ乱数の種で 2 回作ったデータが、一致しません")
	}

	config.Seed++
	if reflect.DeepEqual(first.Sales, seed.Generate(config).Sales) {
		t.Fatal("乱数の種を変えても、売上が同じです")
	}
}

// T-02
func TestScaleMatchesDataDesign(t *testing.T) {
	data := full()

	const days, stores, products = 1096, 10, 200
	// 行事の商品（docs/adr/0079-event-order-deadline.md）は、扱う期間だけ行がある（T-632）
	eventSales := len(data.Sales) - len(regular(data.Sales, func(r seed.Sale) int { return r.ProductID }))
	counts := []struct {
		name      string
		got, want int
	}{
		{"日数", len(data.Days), days},
		{"店舗", len(data.Stores), stores},
		{"商品", len(data.Products), products + 6},
		{"カテゴリ", len(data.Categories), 6},
		{"地域", len(data.Regions), 4},
		{"会員", len(data.Members), 20000},
		{"売上の行", len(data.Sales), days*stores*products + eventSales},
		{"在庫の行", len(data.Inventory), days*stores*products + eventSales},
		{"時間帯別の行", len(data.Hourly), days * stores * 14},
		{"店舗日次の行", len(data.StoreDays), days * stores},
	}
	for _, c := range counts {
		if c.got != c.want {
			t.Errorf("%s: %d 件。%d 件のはず", c.name, c.got, c.want)
		}
	}
	if n := len(data.Visits); n < 1_000_000 || n > 1_300_000 {
		t.Errorf("会員の来店: %d 件。約 115 万件のはず", n)
	}

	if got := data.Days[0].Date.Format(time.DateOnly); got != "2023-12-01" {
		t.Errorf("最初の日: %s", got)
	}
	if got := data.Days[len(data.Days)-1].Date.Format(time.DateOnly); got != "2026-11-30" {
		t.Errorf("最後の日: %s", got)
	}

	regionNames := map[int]string{}
	for _, region := range data.Regions {
		regionNames[region.ID] = region.Name
	}
	perRegion := map[string]int{}
	for _, store := range data.Stores {
		perRegion[regionNames[store.RegionID]]++
	}
	if want := map[string]int{"関東": 3, "関西": 3, "中部": 2, "九州": 2}; !reflect.DeepEqual(perRegion, want) {
		t.Errorf("地域ごとの店舗数: %v", perRegion)
	}

	names := map[string]bool{}
	milk := 0
	for _, product := range data.Products {
		names[product.Name] = true
		if strings.Contains(product.Name, "牛乳") {
			milk++
		}
	}
	if len(names) != len(data.Products) {
		t.Errorf("商品名が重複しています: %d 種類", len(names))
	}
	if milk < 3 {
		t.Errorf("「牛乳」を含む商品が %d つ。3 つ以上のはず", milk)
	}

	// 1 店の 1 日: 客数 約 300 人、客単価 約 1,400 円
	customers, amount := 0, 0
	for _, row := range data.StoreDays {
		customers += row.Customers
	}
	for _, row := range data.Sales {
		amount += row.Amount
	}
	if perDay := customers / len(data.StoreDays); perDay < 250 || perDay > 350 {
		t.Errorf("1 店 1 日の客数: %d 人", perDay)
	}
	if spend := amount / customers; spend < 1200 || spend > 1600 {
		t.Errorf("客単価: %d 円", spend)
	}
}

// T-03
func TestHourlySalesSumToDailySales(t *testing.T) {
	data := full()

	daily := map[storeDay]int{}
	for _, row := range data.Sales {
		daily[storeDay{row.Date, row.StoreID}] += row.Amount
	}
	hourly := map[storeDay]int{}
	for _, row := range data.Hourly {
		if row.Hour < 8 || row.Hour > 21 {
			t.Fatalf("営業時間の外の行があります: %d 時", row.Hour)
		}
		hourly[storeDay{row.Date, row.StoreID}] += row.Amount
	}

	if len(hourly) != len(daily) {
		t.Fatalf("店舗×日の数が違います: 時間帯別 %d、日次 %d", len(hourly), len(daily))
	}
	for key, want := range daily {
		if hourly[key] != want {
			t.Fatalf("%s の店舗 %d: 時間帯の合計 %d 円、日の売上 %d 円",
				key.date.Format(time.DateOnly), key.storeID, hourly[key], want)
		}
	}
}

// T-04
func TestStockoutDaysHaveNoSales(t *testing.T) {
	data := full()

	type key struct {
		date               time.Time
		storeID, productID int
	}
	stockedOut := map[key]bool{}
	for _, row := range data.Inventory {
		if row.StockedOut {
			stockedOut[key{row.Date, row.StoreID, row.ProductID}] = true
		}
	}

	// 欠品の日は、全体の 2〜3%
	ratio := float64(len(stockedOut)) / float64(len(data.Inventory))
	if ratio < 0.02 || ratio > 0.03 {
		t.Errorf("欠品の日の割合: %.2f%%", ratio*100)
	}
	for _, row := range data.Sales {
		if row.Units != 0 && stockedOut[key{row.Date, row.StoreID, row.ProductID}] {
			t.Fatalf("欠品の日に %d 個売れています（%s、店舗 %d、商品 %d）",
				row.Units, row.Date.Format(time.DateOnly), row.StoreID, row.ProductID)
		}
	}
}
