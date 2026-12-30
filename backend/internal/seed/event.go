package seed

import (
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

// 行事の時期だけ扱う商品（docs/adr/0079-event-order-deadline.md）。今の商品の数字を変えないよう、別の乱数の並びから作る。

const (
	eventSellsBefore = 14 // 行事の日の何日前から扱うか
	eventSellsAfter  = 1  // 何日後まで扱うか
	eventLeadDays    = 7  // 入荷までの日数
)

// eventShape は、行事の日を 1 としたときの、扱う期間の日ごとの売れ方（14 日前から翌日まで）。足すと 3 になり、行事の日が約 3 分の 1。
var eventShape = [eventSellsBefore + 1 + eventSellsAfter]float64{
	0.02, 0.02, 0.02, 0.02, 0.02, 0.02, 0.02, 0.06, 0.06, 0.06, 0.06, 0.15, 0.30, 0.75, 1, 0.42,
}

type eventSpec struct {
	name       string
	product    string
	categoryID int
	price      int
	peak       float64  // 規模 1 の店舗で、行事の日に売れる数の見込み
	dates      []string // 行事の日。節分・冬至は国立天文台の暦要項、土用の丑の日は土用の入りのあとの最初の丑の日
}

// 番号は、この並びの順（行事は 1 から、商品は今の商品の次から）
var eventSpecs = []eventSpec{
	{"節分", "恵方巻", categoryDeli, 500, 90, []string{"2024-02-03", "2025-02-02", "2026-02-03", "2027-02-03"}},
	{"バレンタインデー", "ギフトチョコレート", categorySweets, 800, 40, []string{"2024-02-14", "2025-02-14", "2026-02-14", "2027-02-14"}},
	{"土用の丑の日", "うなぎのかば焼き", categoryDeli, 1280, 45, []string{"2024-07-24", "2025-07-19", "2026-07-26", "2027-07-21"}},
	{"冬至", "冬至かぼちゃ", categoryProduce, 250, 60, []string{"2023-12-22", "2024-12-21", "2025-12-22", "2026-12-22", "2027-12-22"}},
	{"クリスマス", "クリスマスケーキ", categorySweets, 2980, 30, []string{"2023-12-24", "2024-12-24", "2025-12-24", "2026-12-24", "2027-12-24"}},
	{"大みそか", "年越しそば", categoryDeli, 380, 100, []string{"2023-12-31", "2024-12-31", "2025-12-31", "2026-12-31", "2027-12-31"}},
}

// eventRows は、行事の商品の行。今の商品の行ができてから足す（addEvents）。
type eventRows struct {
	sales     []Sale
	inventory []Inventory
	orders    []PurchaseOrder
	amount    [][]int // 店舗×日の売上。時間帯別の売上に入れる
}

// simulateEvents は、行事の商品の発注・入庫・販売を、店舗 → 行事 → 年の順に進める。店の日ごとの揺れは、今の商品と同じものを使う。
func (g *generator) simulateEvents() {
	g.events.amount = make([][]int, len(storeSpecs))
	for s := range g.events.amount {
		g.events.amount[s] = make([]int, len(g.data.Days))
	}
	if !g.config.Events {
		return
	}
	rng := rand.New(rand.NewPCG(g.config.Seed, 0x4576656e7473))
	for s := range storeSpecs {
		for e, spec := range eventSpecs {
			for _, date := range spec.dates {
				day, err := time.Parse(time.DateOnly, date)
				if err != nil {
					panic(err) // 上の表の書き間違い
				}
				g.simulateEvent(rng, s, e, int(day.Sub(g.config.From).Hours()/24))
			}
		}
	}
}

// eventPlan は、店舗 s の、行事 1 回分の見込み。日は、データの何日目か（データの外なら負か、最後の日より後）。
type eventPlan struct {
	g          *generator
	pattern    []int // 入庫の曜日
	start, end int   // 扱う期間の、最初の日と最後の日
	peak       float64
}

func (g *generator) planEvent(s int, spec eventSpec, peak int) eventPlan {
	store := storeSpecs[s]
	scale := float64(store.scale * regionScale[store.RegionID])
	return eventPlan{g: g, pattern: deliveryPattern(s, spec.categoryID),
		start: peak - eventSellsBefore, end: peak + eventSellsAfter, peak: float64(spec.peak * scale)}
}

// planned は、その日に売れる数の見込み。
func (e eventPlan) planned(day int) float64 {
	if day < e.start || day > e.end {
		return 0
	}
	return float64(e.peak * eventShape[day-e.start])
}

func (e eventPlan) delivers(day int) bool {
	return day >= e.start && day <= e.end && slices.Contains(e.pattern, e.g.dayAt(day).DayOfWeek)
}

// target は、入荷の日の朝に持つ数。行事の山を見込んだ、次の入庫の前の日までの需要の 1.25 倍 ＋ 4。
func (e eventPlan) target(day int) int {
	need := 0.0
	for d := day; d <= e.end && (d == day || !e.delivers(d)); d++ {
		need += e.planned(d)
	}
	return int(float64(need*safetyStock)) + 4
}

// order は、day の終わりに出す、7 日後の入荷の分の数。今の在庫と、間に届く数（入荷の日 → 数）から、間の日の見込みを引いて決める。
// 入荷の日が入庫の日でないか、足りていれば、0。
func (e eventPlan) order(day, stock int, arriving map[int]int) int {
	arrives := day + eventLeadDays
	if !e.delivers(arrives) {
		return 0
	}
	left := float64(stock)
	for d := day + 1; d < arrives; d++ {
		left = math.Max(0, left+float64(arriving[d])-e.planned(d))
	}
	return max(0, e.target(arrives)-int(math.Round(left)))
}

// simulateEvent は、店舗 s の、行事 e の 1 回分。peak は、行事の日（データの何日目か。データの外なら負か、最後の日より後）。
func (g *generator) simulateEvent(rng *rand.Rand, s, e, peak int) {
	store, spec := storeSpecs[s], eventSpecs[e]
	productID := len(g.data.Products) + e + 1
	plan, last := g.planEvent(s, spec, peak), len(g.data.Days)-1
	start, end := plan.start, plan.end
	if end < 0 || start-eventLeadDays > last {
		return
	}

	stock, selling := 0, false
	arriving := map[int]int{} // 入荷の日 → 発注した数
	for day := max(start, 0) - eventLeadDays; day <= min(end, last); day++ {
		if day >= max(start, 0) {
			received := arriving[day]
			if day == 0 && start < 0 && received == 0 {
				received = plan.target(day) // 扱う期間の途中から始まるデータは、最初の日に入れておく
			}
			selling = selling || received > 0 // 最初の入庫の日から、売り場に並ぶ
			if selling {
				stock += received
				stock -= g.sellEvent(rng, s, productID, spec, day, received, stock, plan.planned(day))
			}
		}
		arrives, units := day+eventLeadDays, plan.order(day, stock, arriving)
		if units == 0 {
			continue
		}
		arriving[arrives] = units
		if day >= 0 {
			g.events.orders = append(g.events.orders, PurchaseOrder{
				OrderedOn: g.data.Days[day].Date, StoreID: store.ID, ProductID: productID, ArrivesOn: g.dayAt(arrives).Date, Units: units,
			})
		}
	}
}

// sellEvent は、行事の商品の 1 日の販売と在庫の行を足し、売れた数を返す。stock は、朝の入庫 received を足した数。
func (g *generator) sellEvent(rng *rand.Rand, s, productID int, spec eventSpec, day, received, stock int, planned float64) int {
	store, date := storeSpecs[s], g.data.Days[day].Date
	units := 0
	if stock > 0 {
		units = min(draw(rng, float64(planned*g.storeShock[s][day])), stock)
	}
	price := float64(float64(spec.price) * g.priceRevision(date))
	yen := max(int(math.Round(float64(price*regionPriceLevel[store.RegionID]))), 1)
	g.events.amount[s][day] += units * yen
	g.events.sales = append(g.events.sales, Sale{Date: date, StoreID: store.ID, ProductID: productID, Units: units, Price: yen, Amount: units * yen})
	g.events.inventory = append(g.events.inventory, Inventory{
		Date: date, StoreID: store.ID, ProductID: productID, StockEnd: stock - units, Received: received, StockedOut: stock == 0,
	})
	return units
}

// addEvents は、行事の商品と一覧を足し、売上・在庫・発注の行を、日付の順に混ぜる（同じ日は、今の商品の後）。
func (g *generator) addEvents() {
	if !g.config.Events {
		return
	}
	for e, spec := range eventSpecs {
		product := Product{ID: len(g.data.Products) + 1, Name: spec.product, CategoryID: spec.categoryID, BasePrice: spec.price}
		g.data.Products = append(g.data.Products, product)
		g.data.LeadTimes = append(g.data.LeadTimes, LeadTime{ProductID: product.ID, Days: eventLeadDays})
		g.data.EventProducts = append(g.data.EventProducts, EventProduct{
			ProductID: product.ID, EventID: e + 1, SellsBefore: eventSellsBefore, SellsAfter: eventSellsAfter,
		})
		for _, date := range spec.dates {
			day, _ := time.Parse(time.DateOnly, date) // 読めることは simulateEvents で見ている
			g.data.EventDates = append(g.data.EventDates, EventDate{EventID: e + 1, Date: day, Name: spec.name})
		}
	}
	g.data.Sales = mergeByDay(g.data.Sales, g.events.sales, func(r Sale) time.Time { return r.Date })
	g.data.Inventory = mergeByDay(g.data.Inventory, g.events.inventory, func(r Inventory) time.Time { return r.Date })
	g.data.PurchaseOrders = mergeByDay(g.data.PurchaseOrders, g.events.orders, func(r PurchaseOrder) time.Time { return r.OrderedOn })
}

// mergeByDay は、日付の順に並んだ rows に、extra の行を日付の順に混ぜる。同じ日は、rows が先。
func mergeByDay[T any](rows, extra []T, day func(T) time.Time) []T {
	slices.SortStableFunc(extra, func(a, b T) int { return day(a).Compare(day(b)) })
	merged := make([]T, 0, len(rows)+len(extra))
	for _, row := range rows {
		for len(extra) > 0 && day(extra[0]).Before(day(row)) {
			merged = append(merged, extra[0])
			extra = extra[1:]
		}
		merged = append(merged, row)
	}
	return append(merged, extra...)
}
