package seed_test

import (
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"storechat/internal/seed"
)

// 今の商品の数。行事の商品（docs/adr/0079-event-order-deadline.md）は、この番号の次から
const regularProducts = 200

// 行事の商品を足さないデータ。足す前と同じ数になるかを見る
var withoutEvents = sync.OnceValue(func() *seed.Dataset {
	config := seed.Default()
	config.Events = false
	return seed.Generate(config)
})

// T-631: 行事の商品 6 つと、行事の日・行事の商品の一覧が入る。行事の日は、暦（国立天文台の暦要項）と合い、データの最後の日より先の分もある
func TestEventsAndTheirProductsAreListed(t *testing.T) {
	data := full()
	category := map[int]string{}
	for _, c := range data.Categories {
		category[c.ID] = c.Name
	}
	product := map[int]seed.Product{}
	for _, p := range data.Products {
		product[p.ID] = p
	}
	want := map[string]struct {
		product, category string
		dates             []string
	}{
		"節分":       {"恵方巻", "惣菜", []string{"2024-02-03", "2025-02-02", "2026-02-03", "2027-02-03"}},
		"バレンタインデー": {"ギフトチョコレート", "菓子", []string{"2024-02-14", "2025-02-14", "2026-02-14", "2027-02-14"}},
		"土用の丑の日":   {"うなぎのかば焼き", "惣菜", []string{"2024-07-24", "2025-07-19", "2026-07-26", "2027-07-21"}},
		"冬至":       {"冬至かぼちゃ", "青果", []string{"2023-12-22", "2024-12-21", "2025-12-22", "2026-12-22", "2027-12-22"}},
		"クリスマス":    {"クリスマスケーキ", "菓子", []string{"2023-12-24", "2024-12-24", "2025-12-24", "2026-12-24", "2027-12-24"}},
		"大みそか":     {"年越しそば", "惣菜", []string{"2023-12-31", "2024-12-31", "2025-12-31", "2026-12-31", "2027-12-31"}},
	}

	names, dates := map[int]string{}, map[string][]string{}
	for _, e := range data.EventDates {
		names[e.EventID] = e.Name
		dates[e.Name] = append(dates[e.Name], e.Date.Format(time.DateOnly))
	}
	if len(dates) != len(want) || len(data.EventProducts) != len(want) {
		t.Fatalf("行事 %d・行事の商品 %d（どちらも %d のはず）", len(dates), len(data.EventProducts), len(want))
	}
	for _, row := range data.EventProducts {
		name := names[row.EventID]
		w, ok := want[name]
		if !ok {
			t.Fatalf("知らない行事です: %+v（%q）", row, name)
		}
		p := product[row.ProductID]
		if p.ID <= regularProducts || p.Name != w.product || category[p.CategoryID] != w.category || p.BasePrice <= 0 {
			t.Errorf("%s の商品: %+v（%s・%s のはず）", name, p, w.product, w.category)
		}
		if row.SellsBefore != 14 || row.SellsAfter != 1 {
			t.Errorf("%s の扱う期間: %d 日前から %d 日後（14 日前から 1 日後のはず）", name, row.SellsBefore, row.SellsAfter)
		}
		if !slices.Equal(dates[name], w.dates) {
			t.Errorf("%s の日: %v（%v のはず）", name, dates[name], w.dates)
		}
	}
}

// eventOf は、行事の商品 → 行事の日の一覧と、扱う期間。
func eventOf(data *seed.Dataset) (map[int]seed.EventProduct, map[int][]time.Time) {
	products, dates := map[int]seed.EventProduct{}, map[int][]time.Time{}
	for _, row := range data.EventProducts {
		products[row.ProductID] = row
		for _, e := range data.EventDates {
			if e.EventID == row.EventID {
				dates[row.ProductID] = append(dates[row.ProductID], e.Date)
			}
		}
	}
	return products, dates
}

// T-632: 行事の商品は、扱う期間だけ売上と在庫の行があり、いちばん売れる日は行事の日
func TestEventProductsSellOnlyAroundTheirDay(t *testing.T) {
	data := full()
	products, dates := eventOf(data)
	if len(products) == 0 {
		t.Fatal("行事の商品がありません")
	}
	type season struct {
		product int
		day     time.Time
	}
	// 日 date が入る、商品の扱う期間の行事の日
	seasonOf := func(product int, date time.Time) (season, bool) {
		row := products[product]
		for _, day := range dates[product] {
			if !date.Before(day.AddDate(0, 0, -row.SellsBefore)) && !date.After(day.AddDate(0, 0, row.SellsAfter)) {
				return season{product, day}, true
			}
		}
		return season{}, false
	}

	type key struct {
		date           time.Time
		store, product int
	}
	units, stores, sales := map[season]map[time.Time]int{}, map[season]map[int]bool{}, map[key]bool{}
	for _, row := range data.Sales {
		if row.ProductID <= regularProducts {
			continue
		}
		in, ok := seasonOf(row.ProductID, row.Date)
		if !ok {
			t.Fatalf("扱う期間の外に、売上の行があります: %+v", row)
		}
		if units[in] == nil {
			units[in], stores[in] = map[time.Time]int{}, map[int]bool{}
		}
		units[in][row.Date] += row.Units
		stores[in][row.StoreID] = true
		sales[key{row.Date, row.StoreID, row.ProductID}] = true
	}
	inventory := 0
	for _, row := range data.Inventory {
		if row.ProductID <= regularProducts {
			continue
		}
		inventory++
		if !sales[key{row.Date, row.StoreID, row.ProductID}] {
			t.Fatalf("売上の行がない在庫の行です: %+v", row)
		}
	}
	if inventory != len(sales) {
		t.Errorf("行事の商品の在庫 %d 行、売上 %d 行（同じはず）", inventory, len(sales))
	}

	first, last := data.Days[0].Date, data.Days[len(data.Days)-1].Date
	seen := 0
	for product, days := range dates {
		for _, day := range days {
			if day.Before(first) || day.After(last) {
				continue
			}
			seen++
			in := season{product, day}
			if len(stores[in]) != len(data.Stores) {
				t.Errorf("商品 %d の %s: %d 店舗で扱う（%d のはず）", product, day.Format(time.DateOnly), len(stores[in]), len(data.Stores))
			}
			total := 0
			for date, sold := range units[in] {
				total += sold
				if sold > units[in][day] {
					t.Errorf("商品 %d は、%s（%d 個）より %s（%d 個）に売れています", product,
						day.Format(time.DateOnly), units[in][day], date.Format(time.DateOnly), sold)
				}
			}
			if share := float64(units[in][day]) / float64(total); share < 0.28 || share > 0.39 {
				t.Errorf("商品 %d の %s に売れる割合: %.2f（約 3 分の 1 のはず）", product, day.Format(time.DateOnly), share)
			}
		}
	}
	if seen != 18 { // 6 つの行事 × 3 回
		t.Errorf("データの中の行事: %d 回（18 回のはず）", seen)
	}
}

// regular は、今の商品の行だけを返す。
func regular[T any](rows []T, product func(T) int) []T {
	return slices.DeleteFunc(slices.Clone(rows), func(row T) bool { return product(row) > regularProducts })
}

// T-633: 行事の商品を足しても、今の 200 商品の売上・在庫・発注と、客数・会員の来店は変わらない
func TestAddingEventsKeepsTheRegularNumbers(t *testing.T) {
	data, before := full(), withoutEvents()
	if len(before.Products) != regularProducts || len(before.EventProducts) != 0 || len(data.Products) != regularProducts+6 {
		t.Fatalf("商品: 足す前 %d、足した後 %d", len(before.Products), len(data.Products))
	}
	for name, same := range map[string]bool{
		"商品":      reflect.DeepEqual(data.Products[:regularProducts], before.Products),
		"売上":      slices.Equal(regular(data.Sales, func(r seed.Sale) int { return r.ProductID }), before.Sales),
		"在庫":      slices.Equal(regular(data.Inventory, func(r seed.Inventory) int { return r.ProductID }), before.Inventory),
		"発注":      slices.Equal(regular(data.PurchaseOrders, func(r seed.PurchaseOrder) int { return r.ProductID }), before.PurchaseOrders),
		"入荷までの日数": slices.Equal(regular(data.LeadTimes, func(r seed.LeadTime) int { return r.ProductID }), before.LeadTimes),
		"入庫の予定":   slices.Equal(data.DeliverySchedules, before.DeliverySchedules),
		"客数":      slices.Equal(data.StoreDays, before.StoreDays),
		"会員":      slices.Equal(data.Members, before.Members),
		"会員の来店":   slices.Equal(data.Visits, before.Visits),
	} {
		if !same {
			t.Errorf("%s が、行事の商品を足す前と違います", name)
		}
	}
	// 先月（11 月）は、時間帯別の売上も同じ
	november := func(rows []seed.HourlySale) []seed.HourlySale {
		return slices.DeleteFunc(slices.Clone(rows), func(row seed.HourlySale) bool { return row.Date.Month() != time.November })
	}
	if !slices.Equal(november(data.Hourly), november(before.Hourly)) {
		t.Error("11 月の時間帯別の売上が、行事の商品を足す前と違います")
	}
	if slices.Equal(data.Hourly, before.Hourly) {
		t.Error("行事の時期の時間帯別の売上に、行事の商品が入っていません")
	}
}

// T-634: 行事の商品は、入荷の 7 日前に発注し、入庫と合う（入庫の曜日と数は、ほかの商品と同じ T-485 で見る）。
// 行事の山を見込んで発注するので、行事の日に売り場が空のまま始まる店舗は、ほとんど無い
func TestEventProductsAreOrderedAWeekAhead(t *testing.T) {
	data := full()
	products, dates := eventOf(data)
	lead := leadDays(t, data)
	orders := map[orderKey]int{}
	for _, o := range data.PurchaseOrders {
		if _, ok := products[o.ProductID]; !ok {
			continue
		}
		if days := int(o.ArrivesOn.Sub(o.OrderedOn).Hours() / 24); days != 7 || lead[o.ProductID] != 7 {
			t.Fatalf("入荷まで %d 日（一覧は %d 日。どちらも 7 日のはず）: %+v", days, lead[o.ProductID], o)
		}
		orders[orderKey{o.StoreID, o.ProductID, o.ArrivesOn}] = o.Units
	}
	received, empty, days := 0, 0, 0
	for _, row := range data.Inventory {
		if _, ok := products[row.ProductID]; !ok {
			continue
		}
		if row.Received > 0 {
			received++
			if got := orders[orderKey{row.StoreID, row.ProductID, row.Date}]; got != row.Received {
				t.Fatalf("入庫 %d に、同じ数の発注がありません（発注 %d）: %+v", row.Received, got, row)
			}
		}
		if slices.ContainsFunc(dates[row.ProductID], row.Date.Equal) {
			days++
			if row.StockedOut {
				empty++
			}
		}
	}
	if received != len(orders) || received == 0 {
		t.Errorf("行事の商品の発注 %d 件、入庫 %d 件（同じはず。最後の日に、届いていない発注は無い）", len(orders), received)
	}
	if days != 180 || empty > 9 { // 18 回 × 10 店舗の 5% まで
		t.Errorf("行事の日に欠品で始まった組: %d / %d", empty, days)
	}
}
