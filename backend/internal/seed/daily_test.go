package seed_test

import (
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"storechat/internal/seed"
)

// 前の日までのデータに、次の日を 1 日ずつ足す（docs/adr/0090-daily-synthetic-data.md）

func day(year int, month time.Month, d int) time.Time {
	return time.Date(year, month, d, 0, 0, 0, 0, time.UTC)
}

// extended は、全期間のデータの続き。2026-12-01 から 2027-12-31 までの 396 日
var extended = sync.OnceValues(func() ([]*seed.Dataset, error) {
	return extend(seed.Default(), full(), day(2027, time.December, 31))
})

// extend は、data の次の日から until までを、1 日ずつ作る。
func extend(config seed.Config, data *seed.Dataset, until time.Time) ([]*seed.Dataset, error) {
	daily, state := seed.NewDaily(config), seed.StateOf(data)
	var days []*seed.Dataset
	for state.Last.Before(until) {
		next, after, err := daily.Next(state)
		if err != nil {
			return days, err
		}
		days, state = append(days, next), after
	}
	return days, nil
}

func mustExtend(t *testing.T) []*seed.Dataset {
	t.Helper()
	days, err := extended()
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 396 {
		t.Fatalf("足した日: %d 日（396 日のはず）", len(days))
	}
	return days
}

// T-747: 足した日の在庫は、前の日の在庫 ＋ 入庫 − 販売と合う。11/30 までの発注が 12/1 から届き、入庫には同じ数の発注がある
func TestAddedDaysCarryStockAndOrdersForward(t *testing.T) {
	data := full()
	lead := leadDays(t, data)
	last := data.Days[len(data.Days)-1].Date
	category := map[int]int{}
	for _, p := range data.Products {
		category[p.ID] = p.CategoryID
	}
	scheduled := map[[3]int]bool{}
	for _, s := range data.DeliverySchedules {
		scheduled[[3]int{s.StoreID, s.CategoryID, s.DayOfWeek}] = true
	}

	stock := map[[2]int]int{}
	for _, row := range data.Inventory {
		if row.Date.Equal(last) {
			stock[[2]int{row.StoreID, row.ProductID}] = row.StockEnd
		}
	}
	ordered, open := map[orderKey]int{}, 0
	for _, o := range data.PurchaseOrders {
		if o.ArrivesOn.After(last) {
			ordered[orderKey{o.StoreID, o.ProductID, o.ArrivesOn}] = o.Units
			open++
		}
	}
	if open == 0 {
		t.Fatal("11/30 までに出して、まだ届いていない発注がありません")
	}

	arrived, failed, carried := 0, 0, 0
	for _, added := range mustExtend(t) {
		today := added.Days[0].Date
		if len(added.Days) != 1 || !today.Equal(last.AddDate(0, 0, 1)) {
			t.Fatalf("%s の次の日が %v です", last.Format(time.DateOnly), added.Days)
		}
		last = today
		units, rows := map[[2]int]int{}, 0
		for _, row := range added.Sales {
			if !row.Date.Equal(today) || row.Units < 0 || row.Price <= 0 || row.Amount != row.Units*row.Price {
				t.Fatalf("売上の行が違います: %+v", row)
			}
			units[[2]int{row.StoreID, row.ProductID}] = row.Units
			if row.ProductID <= regularProducts {
				rows++
			}
		}
		if rows != len(data.Stores)*regularProducts || len(added.Sales) != len(added.Inventory) || len(units) != len(added.Sales) {
			t.Fatalf("%s: 売上 %d 行（行事の商品を除くと %d）、在庫 %d 行", today.Format(time.DateOnly), len(added.Sales), rows, len(added.Inventory))
		}

		after := map[[2]int]int{}
		for _, row := range added.Inventory {
			pair, key := [2]int{row.StoreID, row.ProductID}, orderKey{row.StoreID, row.ProductID, today}
			before := stock[pair]
			if !row.Date.Equal(today) || row.StockEnd != before+row.Received-units[pair] || row.StockEnd < 0 || row.StockedOut != (before+row.Received == 0) {
				t.Fatalf("前の日の在庫 %d、販売 %d と合いません: %+v", before, units[pair], row)
			}
			if row.Received > 0 && ordered[key] != row.Received {
				t.Fatalf("入庫に、同じ数の発注がありません（発注 %d）: %+v", ordered[key], row)
			}
			if ordered[key] > 0 {
				arrived++
				if row.Received == 0 {
					failed++
				} else if today.Before(day(2026, time.December, 3)) {
					carried++
				}
				delete(ordered, key)
			}
			after[pair] = row.StockEnd
		}
		stock = after

		for _, o := range added.PurchaseOrders {
			key := orderKey{o.StoreID, o.ProductID, o.ArrivesOn}
			if !o.OrderedOn.Equal(today) || !o.ArrivesOn.Equal(today.AddDate(0, 0, lead[o.ProductID])) || o.Units <= 0 {
				t.Fatalf("発注の行が違います: %+v", o)
			}
			if !scheduled[[3]int{o.StoreID, category[o.ProductID], weekdayOf(o.ArrivesOn)}] || ordered[key] != 0 {
				t.Fatalf("入庫の予定のない曜日か、同じ入荷の日の 2 つ目の発注です: %+v", o)
			}
			ordered[key] = o.Units
		}
	}
	if share := float64(carried) / float64(open); share < 0.9 {
		t.Errorf("11/30 までの発注 %d 件のうち、届いたのは %d 件", open, carried)
	}
	if share := float64(failed) / float64(arrived); share < 0.035 || share > 0.055 {
		t.Errorf("届かなかった発注: %d / %d（%.2f%%）", failed, arrived, 100*share)
	}
}

// T-748: 足した 12 月は、前の年の 12 月から大きく外れない。時間帯別の合計は、その日の売上と一致する
func TestAddedDecemberLooksLikeTheLastOne(t *testing.T) {
	type month struct {
		sales, customers, visits, visited, empty, rows float64
		category                                       [7]float64
	}
	data := full()
	category := map[int]int{}
	for _, p := range data.Products {
		category[p.ID] = p.CategoryID
	}
	add := func(m *month, d *seed.Dataset, in func(time.Time) bool) {
		for _, row := range d.Sales {
			if in(row.Date) && row.ProductID <= regularProducts {
				m.sales += float64(row.Amount)
				m.category[category[row.ProductID]] += float64(row.Amount)
			}
		}
		for _, row := range d.StoreDays {
			if in(row.Date) {
				m.customers += float64(row.Customers)
			}
		}
		for _, row := range d.Visits {
			if in(row.Date) {
				m.visits++
				m.visited += float64(row.Amount)
			}
		}
		for _, row := range d.Inventory {
			if in(row.Date) && row.ProductID <= regularProducts {
				m.rows++
				if row.StockedOut {
					m.empty++
				}
			}
		}
	}
	var before, now month
	add(&before, data, func(date time.Time) bool { return date.Year() == 2025 && date.Month() == time.December })
	december := mustExtend(t)[:31]
	nextVisit := data.Visits[len(data.Visits)-1].ID + 1
	for _, added := range december {
		add(&now, added, func(time.Time) bool { return true })
		daily, hourly := map[int]int{}, map[int]int{}
		for _, row := range added.Sales {
			daily[row.StoreID] += row.Amount
		}
		for _, row := range added.Hourly {
			hourly[row.StoreID] += row.Amount
		}
		if len(added.Hourly) != len(data.Stores)*14 || len(added.StoreDays) != len(data.Stores) {
			t.Fatalf("時間帯別 %d 行、客数 %d 行", len(added.Hourly), len(added.StoreDays))
		}
		for store, amount := range daily {
			if hourly[store] != amount {
				t.Fatalf("%s の店舗 %d: 時間帯の合計 %d 円、日の売上 %d 円", added.Days[0].Date.Format(time.DateOnly), store, hourly[store], amount)
			}
		}
		for _, row := range added.Visits {
			if row.ID != nextVisit {
				t.Fatalf("来店の番号が %d です（%d のはず）", row.ID, nextVisit)
			}
			nextVisit++
		}
		if len(added.Members) != 0 || len(added.Products) != 0 || len(added.Stores) != 0 {
			t.Fatal("足した日に、一覧の行が入っています")
		}
	}

	near := func(name string, got, want, tolerance float64) {
		t.Helper()
		t.Logf("%s: 前の年の %.3f 倍", name, got/want)
		if math.Abs(got/want-1) > tolerance {
			t.Errorf("%s: 前の年の %.2f 倍（±%.0f%% のはず）", name, got/want, 100*tolerance)
		}
	}
	near("売上", now.sales, before.sales, 0.15)
	near("客数", now.customers, before.customers, 0.15)
	near("会員の来店", now.visits, before.visits, 0.15)
	near("来店 1 回の金額", now.visited/now.visits, before.visited/before.visits, 0.03)
	for c := 1; c <= 6; c++ {
		near(data.Categories[c-1].Name, now.category[c], before.category[c], 0.45)
	}
	if share := now.empty / now.rows; share < 0.02 || share > 0.035 {
		t.Errorf("欠品の日の割合: %.2f%%（前の年の 12 月は %.2f%%）", 100*share, 100*before.empty/before.rows)
	}
}

// T-749: 足した日の販促は、1 週間ずつ、商品ごとに平均で年 6〜10 回、10〜30% 引き。月をまたがない
func TestAddedPromotionsLastOneWeekWithinAMonth(t *testing.T) {
	days := mustExtend(t)
	runs := make([]int, regularProducts+1)
	length := make([]int, regularProducts+1)
	for _, added := range days {
		on := map[int]bool{}
		for _, row := range added.Sales {
			if row.OnPromotion && row.StoreID == 1 {
				on[row.ProductID] = true
			}
		}
		first := added.Days[0].Date.Day() == 1
		for p := 1; p <= regularProducts; p++ {
			if length[p] > 0 && (!on[p] || first) {
				if length[p]%7 != 0 {
					t.Fatalf("商品 %d の販促が %d 日で終わりました（%s の前の日）", p, length[p], added.Days[0].Date.Format(time.DateOnly))
				}
				length[p] = 0
			}
			if on[p] {
				if length[p]%7 == 0 {
					runs[p]++
				}
				length[p]++
			}
		}
	}
	total := 0
	for p := 1; p <= regularProducts; p++ {
		total += runs[p]
		if runs[p] > 13 { // 13 か月。1 か月に 1 回まで
			t.Errorf("商品 %d の販促: %d 回", p, runs[p])
		}
	}
	if perYear := float64(total) / regularProducts * 365 / float64(len(days)); perYear < 6 || perYear > 10 {
		t.Errorf("商品ごとの販促: 平均で年 %.1f 回（6〜10 回のはず）", perYear)
	}
}

// T-750: 足した日の行事の商品は、扱う期間だけ売れ、いちばん売れるのは行事の日。入荷の 7 日前に発注する
func TestAddedDaysSellEventProductsAroundTheirDay(t *testing.T) {
	products, dates := eventOf(full())
	type season struct {
		product int
		day     time.Time
	}
	units := map[season]map[time.Time]int{}
	amount := map[time.Time]int{}
	received, orders := 0, 0
	for _, added := range mustExtend(t) {
		today := added.Days[0].Date
		for _, row := range added.Sales {
			if row.ProductID <= regularProducts {
				continue
			}
			found := false
			for _, day := range dates[row.ProductID] {
				if !today.Before(day.AddDate(0, 0, -products[row.ProductID].SellsBefore)) && !today.After(day.AddDate(0, 0, products[row.ProductID].SellsAfter)) {
					in := season{row.ProductID, day}
					if units[in] == nil {
						units[in] = map[time.Time]int{}
					}
					units[in][today] += row.Units
					found = true
				}
			}
			if !found {
				t.Fatalf("扱う期間の外に、売上の行があります: %+v", row)
			}
			amount[today] += row.Amount
		}
		for _, row := range added.Inventory {
			if row.ProductID > regularProducts && row.Received > 0 {
				received++
			}
		}
		for _, o := range added.PurchaseOrders {
			// 足した最後の日（2027-12-31）より後に届く発注は、まだ入庫していない
			if o.ProductID > regularProducts && !o.ArrivesOn.After(day(2027, time.December, 31)) {
				orders++
			}
		}
	}
	if received != orders || orders == 0 {
		t.Errorf("行事の商品の発注 %d 件、入庫 %d 件（同じはず）", orders, received)
	}
	if len(units) != 9 { // 2026-12 の 3 つと、2027 年の 6 つ
		t.Errorf("行事: %d 回（9 回のはず）", len(units))
	}
	for in, sold := range units {
		total := 0
		for date, n := range sold {
			total += n
			if n > sold[in.day] {
				t.Errorf("商品 %d は、%s（%d 個）より %s（%d 個）に売れています", in.product, in.day.Format(time.DateOnly), sold[in.day], date.Format(time.DateOnly), n)
			}
		}
		if in.day.Equal(day(2027, time.December, 31)) {
			continue // 次の日（2028-01-01）は、まだ足していない
		}
		if share := float64(sold[in.day]) / float64(total); share < 0.28 || share > 0.39 {
			t.Errorf("商品 %d の %s に売れる割合: %.2f（約 3 分の 1 のはず）", in.product, in.day.Format(time.DateOnly), share)
		}
	}
}

// T-751: 足した日の気温は、平年値 ＋ 架空のずれ。ずれの性質が、3 年分の観測値と近い
func TestAddedWeatherVariesAroundTheNormals(t *testing.T) {
	data := full()
	type monthDay struct {
		month  time.Month
		day    int
		region int
	}
	normal := map[monthDay]int{}
	for _, row := range data.Weather {
		normal[monthDay{row.Date.Month(), row.Date.Day(), row.RegionID}] = row.NormalTenths
	}
	regions := len(data.Regions)
	deviations := make([][]float64, regions+1)
	for _, added := range mustExtend(t) {
		if len(added.Weather) != regions {
			t.Fatalf("気温: %d 行（%d のはず）", len(added.Weather), regions)
		}
		for _, row := range added.Weather {
			if want := normal[monthDay{row.Date.Month(), row.Date.Day(), row.RegionID}]; row.NormalTenths != want || !row.Date.Equal(added.Days[0].Date) {
				t.Fatalf("平年値が違います（%d のはず）: %+v", want, row)
			}
			deviations[row.RegionID] = append(deviations[row.RegionID], float64(row.MeanTenths-row.NormalTenths)/10)
		}
	}
	var mean, sd, lag, together float64
	pairs := 0
	for r := 1; r <= regions; r++ {
		x := deviations[r]
		m, squares := 0.0, 0.0
		for _, v := range x {
			m += v / float64(len(x))
		}
		for _, v := range x {
			squares += (v - m) * (v - m) / float64(len(x))
		}
		mean += m / float64(regions)
		sd += math.Sqrt(squares) / float64(regions)
		lag += correlation(x[:len(x)-1], x[1:]) / float64(regions)
		for other := r + 1; other <= regions; other++ {
			together += correlation(x, deviations[other])
			pairs++
		}
	}
	together /= float64(pairs)
	for _, c := range []struct {
		name                 string
		got, want, tolerance float64
	}{
		{"平均", mean, 1.3, 0.6}, {"標準偏差", sd, 2.5, 0.4}, {"次の日との相関", lag, 0.7, 0.1}, {"地域どうしの相関", together, 0.76, 0.1},
	} {
		t.Logf("気温のずれの%s: %.2f", c.name, c.got)
		if math.Abs(c.got-c.want) > c.tolerance {
			t.Errorf("気温のずれの%s: %.2f（%.2f ± %.1f のはず）", c.name, c.got, c.want, c.tolerance)
		}
	}
}

// T-752: 祝日の一覧に 2027 年の 17 日がある（内閣府の一覧）。一覧に無い年の日は、足さずに失敗で終わる
func TestAddingStopsWhereTheHolidaysEnd(t *testing.T) {
	var got []string
	days := mustExtend(t)
	for _, added := range days {
		if added.Days[0].IsHoliday && added.Days[0].Date.Year() == 2027 {
			got = append(got, added.Days[0].Date.Format("01-02"))
		}
	}
	want := "01-01 01-11 02-11 02-23 03-21 03-22 04-29 05-03 05-04 05-05 07-19 08-11 09-20 09-23 10-11 11-03 11-23"
	if strings.Join(got, " ") != want {
		t.Errorf("2027 年の祝日: %v", got)
	}

	more, err := extend(seed.Default(), full(), day(2028, time.January, 1))
	if err == nil || !strings.Contains(err.Error(), "2028") || !strings.Contains(err.Error(), "祝日") {
		t.Errorf("祝日の一覧に無い年なのに、失敗の理由が違います: %v", err)
	}
	if len(more) != len(days) {
		t.Errorf("失敗までに足した日: %d 日（%d 日のはず）", len(more), len(days))
	}
}
