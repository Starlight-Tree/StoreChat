package seed

import (
	"math"
	"math/rand/v2"
	"slices"
	"sort"
	"time"
)

const (
	targetDailySales = 370000.0 // 販促などを除いた、1 店の 1 日の売上の目安（円）
	memberShare      = 0.35     // 客数のうち、会員の来店の割合
	safetyStock      = 1.25     // 次の入庫までの需要の、何倍を持つか
	deliveryFailure  = 0.045    // 入庫が来ない確率
	demandSurge      = 0.002    // 需要が急に増える確率

	// 実データの傾向に合わせる揺れ（docs/adr/0058-realistic-seed.md）
	monthShiftSD  = 0.106 // 月の水準の年ごとのずれ（対数の標準偏差）。測ると約 0.09 になる大きさ（年が少なく、年の平均を引くぶん小さく出る）
	monthShiftRho = 0.24  // 月のずれの、翌月との相関
	storeShockSD  = 0.075 // 店の日ごとの揺れ（対数の標準偏差）。同じ店のカテゴリ間の相関が約 0.20 になる大きさ
)

// 入庫する曜日（1 が月曜）。週 2〜3 回
var deliveryPatterns = [][]int{{1, 4}, {2, 5}, {1, 3, 6}}

type promotion struct {
	discount float64 // 値引きの率
	lift     float64 // 販売数の倍率
}

type generator struct {
	rng        *rand.Rand
	config     Config
	data       *Dataset
	baseDemand []float64     // 商品ごとの、1 店の 1 日の基本の販売数
	preference [][]float64   // 地域×カテゴリの好み
	promotions [][]promotion // 商品×日

	// 旬のずれと店の日ごとの揺れ。今の乱数の並びを変えないよう、別の並びから取る（ADR-0006・ADR-0058）
	shocks     *rand.Rand
	monthOfDay []int       // 日 → データの最初の月から数えた月
	monthShift [][]float64 // カテゴリ×月の倍率
	lastLevel  []float64   // カテゴリごとの、最後の月のずれの元の値。続きの月（daily.go）が、ここからつながる
	storeShock [][]float64 // 店舗×日の倍率

	drinkHeat [][]float64 // 地域×日の、飲料の気温への反応の倍率（docs/adr/0062-weather.md）

	events eventRows // 行事の商品の行（docs/adr/0079-event-order-deadline.md）

	regulars   [][]regular // 店舗ごとの会員。登録日の順
	cumulative [][]float64 // regulars の、来る回数の多さの累計
	registered []int       // 店舗ごとの、その日までに登録した人数
}

// Generate は、config のデータを作る。
func Generate(config Config) *Dataset { return generate(config).data }

func generate(config Config) *generator {
	g := &generator{
		rng:    rand.New(rand.NewPCG(config.Seed, 0x53746f726543)),
		shocks: rand.New(rand.NewPCG(config.Seed, 0x5265616c6973)),
		config: config,
		data:   &Dataset{Seed: config.Seed, To: config.To, Regions: slices.Clone(regions), Categories: slices.Clone(categories)},
	}
	for _, spec := range storeSpecs {
		g.data.Stores = append(g.data.Stores, spec.Store)
	}
	g.makeProducts()
	g.makeCalendar()
	g.makeWeather()
	g.makeDemand()
	g.makePromotions()
	g.makeShocks()
	g.simulateEvents()
	g.simulateSales()
	g.makeOpenOrders()
	g.makeDeliverySchedules()
	g.makeLeadTimes()
	g.addEvents()
	g.makeMembers()
	g.makeVisits()
	return g
}

// Calendar は、config の種と日付だけのデータを作る（Load が使う分）。中身は Generate と同じで、日付だけは、
// 続きの日（daily.go）が入るように、祝日が分かっている終わりまである。
func Calendar(config Config) *Dataset {
	data := &Dataset{Seed: config.Seed, To: config.To}
	last := config.To
	for holidaysListed(last.AddDate(0, 0, 1).Year()) {
		last = last.AddDate(0, 0, 1)
	}
	for day := config.From; !day.After(last); day = day.AddDate(0, 0, 1) {
		data.Days = append(data.Days, dayOf(day))
	}
	return data
}

func (g *generator) between(low, high float64) float64 {
	return low + float64(g.rng.Float64()*(high-low))
}

func (g *generator) makeProducts() {
	for _, s := range shelves {
		for _, v := range s.variants {
			for _, it := range s.items {
				price := int(math.Round(float64(float64(it.price) * v.rate)))
				g.data.Products = append(g.data.Products, Product{
					ID: len(g.data.Products) + 1, Name: it.name + v.suffix, CategoryID: s.categoryID, BasePrice: price,
				})
			}
		}
	}
}

func (g *generator) makeCalendar() {
	for day := g.config.From; !day.After(g.config.To); day = day.AddDate(0, 0, 1) {
		g.data.Days = append(g.data.Days, dayOf(day))
	}
}

// dayOf は、日付の曜日と休み。
func dayOf(date time.Time) Day {
	weekday := int(date.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	return Day{Date: date, DayOfWeek: weekday, IsHoliday: holidays[date.Format(time.DateOnly)], IsLongHoliday: isLongHoliday(date)}
}

// 年末年始・ゴールデンウィーク・お盆
func isLongHoliday(day time.Time) bool {
	m, d := day.Month(), day.Day()
	return (m == time.December && d >= 29) || (m == time.January && d <= 3) ||
		(m == time.April && d >= 29) || (m == time.May && d <= 6) ||
		(m == time.August && d >= 13 && d <= 16)
}

// 商品の人気。少数がよく売れ、一部はほとんど売れない（売れない日が多くなる）
func (g *generator) makeDemand() {
	weights := make([]float64, len(g.data.Products))
	total := 0.0
	for i, p := range g.data.Products {
		u := g.rng.Float64()
		weight := 0.08 + float64(float64(u*u*u)*4)
		if g.rng.Float64() < 0.06 {
			weight = g.between(0.01, 0.04)
		}
		weights[i] = weight
		total += float64(weight * float64(p.BasePrice))
	}
	g.baseDemand = make([]float64, len(weights))
	for i, weight := range weights {
		g.baseDemand[i] = float64(weight * targetDailySales / total)
	}

	g.preference = make([][]float64, len(regions))
	for r := range g.preference {
		g.preference[r] = make([]float64, len(categories))
		for c := range g.preference[r] {
			g.preference[r][c] = g.between(0.85, 1.15)
		}
	}
}

// 販促は、商品ごとに年 6〜10 回、1 週間
func (g *generator) makePromotions() {
	days := len(g.data.Days)
	g.promotions = make([][]promotion, len(g.data.Products))
	for p := range g.promotions {
		g.promotions[p] = make([]promotion, days)
		for yearStart := 0; yearStart < days; yearStart += 365 {
			count := 6 + g.rng.IntN(5)
			slot := 365 / count
			for k := range count {
				start := yearStart + k*slot + g.rng.IntN(slot-7)
				promo := promotion{discount: g.between(0.10, 0.30), lift: g.between(1.3, 2.0)}
				for d := start; d < start+7 && d < days; d++ {
					g.promotions[p][d] = promo
				}
			}
		}
	}
}

// makeShocks は、旬のずれ（カテゴリ×月）と、店の日ごとの揺れ（店舗×日）を作る（docs/adr/0058-realistic-seed.md）。
// 旬のずれは、翌月とつながる。6 か月以上ある年は、年の平均を 0 にして、年の水準を変えない。
func (g *generator) makeShocks() {
	days := len(g.data.Days)
	first := g.config.From.Year()*12 + int(g.config.From.Month()) - 1
	g.monthOfDay = make([]int, days)
	for d, day := range g.data.Days {
		g.monthOfDay[d] = day.Date.Year()*12 + int(day.Date.Month()) - 1 - first
	}
	months := g.monthOfDay[days-1] + 1
	perYear := make([]int, (first+months-1)/12-first/12+1)
	for k := range months {
		perYear[(first+k)/12-first/12]++
	}

	g.monthShift = make([][]float64, len(categories))
	g.lastLevel = make([]float64, len(categories))
	for c := range g.monthShift {
		shift := make([]float64, months)
		u := 0.0
		for k := range shift {
			e := g.shocks.NormFloat64()
			if k == 0 {
				u = e
			} else {
				u = float64(monthShiftRho*u) + float64(math.Sqrt(1-monthShiftRho*monthShiftRho)*e)
			}
			shift[k] = float64(monthShiftSD * u)
		}
		g.lastLevel[c] = u
		sums := make([]float64, len(perYear))
		for k, value := range shift {
			sums[(first+k)/12-first/12] += value
		}
		for k := range shift {
			if y := (first+k)/12 - first/12; perYear[y] >= 6 {
				shift[k] -= sums[y] / float64(perYear[y])
			}
			shift[k] = math.Exp(shift[k])
		}
		g.monthShift[c] = shift
	}

	g.storeShock = make([][]float64, len(storeSpecs))
	for s := range g.storeShock {
		g.storeShock[s] = make([]float64, days)
		for d := range days {
			g.storeShock[s][d] = dailyShock(g.shocks)
		}
	}
}

// dailyShock は、店の 1 日の揺れの倍率。平均は 1。
func dailyShock(rng *rand.Rand) float64 {
	return math.Exp(float64(storeShockSD*rng.NormFloat64()) - float64(storeShockSD*storeShockSD)/2)
}

// 1 日の需要の、商品によらない部分と、曜日・季節の倍率
func (g *generator) calendarFactor(categoryID int, day Day, index int) float64 {
	factor := season[categoryID][day.Date.Month()-1]
	switch {
	case categoryID == categoryDeli && day.DayOfWeek <= 5:
		factor = float64(factor * 1.10)
	case categoryID == categoryDeli:
		factor = float64(factor * 0.75)
	case day.DayOfWeek == 5:
		factor = float64(factor * 1.10)
	case day.DayOfWeek >= 6:
		factor = float64(factor * 1.20)
	default:
		factor = float64(factor * 0.90)
	}
	if day.IsHoliday || day.IsLongHoliday {
		factor = float64(factor * 1.12)
	}
	growth := 1 + float64(0.02*float64(index)/365) // 年の伸び
	return float64(factor * growth)
}

// 期待する需要のまわりでばらつく販売数。需要が小さい商品は、0 の日が多くなる
func (g *generator) sample(expected float64) int { return draw(g.rng, expected) }

func draw(rng *rand.Rand, expected float64) int {
	z := float64((rng.Float64() + rng.Float64() + rng.Float64() - 1.5) * 2)
	value := expected + float64(math.Sqrt(expected)*z) + rng.Float64()
	if value < 0 {
		return 0
	}
	return int(value)
}

// deliveryPattern は、店舗（storeSpecs の何番目か）とカテゴリの、入庫する曜日。
func deliveryPattern(storeIndex, categoryID int) []int {
	return deliveryPatterns[(storeIndex+categoryID)%len(deliveryPatterns)]
}

// makeDeliverySchedules は、入庫の予定（店舗 × カテゴリ × 曜日）を作る。入庫の量を決める曜日（deliveryPattern）と同じもので、
// 乱数は使わない（今あるデータの数字を変えない。docs/adr/0052-stock-outlook.md）。
func (g *generator) makeDeliverySchedules() {
	for s := range storeSpecs {
		for _, category := range g.data.Categories {
			for _, weekday := range deliveryPattern(s, category.ID) {
				g.data.DeliverySchedules = append(g.data.DeliverySchedules,
					DeliverySchedule{StoreID: g.data.Stores[s].ID, CategoryID: category.ID, DayOfWeek: weekday})
			}
		}
	}
}

func daysToNextDelivery(pattern []int, weekday int) int {
	for ahead := 1; ahead <= 7; ahead++ {
		if slices.Contains(pattern, (weekday-1+ahead)%7+1) {
			return ahead
		}
	}
	return 7
}

// 日 → 店舗 → 商品の順に、入庫・販売・在庫を進める
func (g *generator) simulateSales() {
	days, stores, products := len(g.data.Days), len(storeSpecs), len(g.data.Products)
	g.data.Sales = make([]Sale, 0, days*stores*products)
	g.data.Inventory = make([]Inventory, 0, days*stores*products)
	g.data.Hourly = make([]HourlySale, 0, days*stores*len(hourProfile))
	g.data.StoreDays = make([]StoreDay, 0, days*stores)
	stock := make([]int, stores*products)

	for d, day := range g.data.Days {
		revision := g.priceRevision(day.Date)
		for s, store := range storeSpecs {
			total := 0
			for p, product := range g.data.Products {
				// 入庫の量は、販促を見込まずに決める。販促で急に売れると、欠品する
				slot := s*products + p
				pattern := deliveryPattern(s, product.CategoryID)
				received := 0
				if d == 0 || slices.Contains(pattern, day.DayOfWeek) {
					target := g.orderTarget(s, p, pattern, day, d)
					// 発注は、入荷までの日数だけ前の日の終わりに出す。数は、その日の終わりの在庫から間の日の見込みを引いた数を、
					// 入荷の日の朝の在庫と見込んで決める（1 日なら、今の在庫そのもの）。最初の日より前に出したはずの分は、表に残さない
					lead := g.leadDays(product.CategoryID)
					base := stock[slot]
					if lead > 1 && d >= lead {
						base = g.stockAtArrival(s, p, g.stockEnd(s, p, d-lead), d-lead, d)
					}
					arrives := g.rng.Float64() >= deliveryFailure // 入庫が来るか。乱数は、今と同じ位置で引く
					if target > base {
						if d >= lead {
							g.data.PurchaseOrders = append(g.data.PurchaseOrders, PurchaseOrder{
								OrderedOn: g.data.Days[d-lead].Date, StoreID: store.ID, ProductID: product.ID,
								ArrivesOn: day.Date, Units: target - base,
							})
						}
						if arrives {
							received = target - base
							stock[slot] += received
						}
					}
				}

				units, amount := g.sell(s, p, day, d, revision, stock[slot], received)
				stock[slot] -= units
				total += amount
			}
			g.closeStore(s, day, d, total)
		}
	}
}

// sell は、店舗 s・商品 p の 1 日の販売と在庫の行を足し、売れた数と金額を返す。stock は、朝の入庫 received を足した数。
func (g *generator) sell(s, p int, day Day, d int, revision float64, stock, received int) (units, amount int) {
	store, product := storeSpecs[s], g.data.Products[p]
	expected := g.planned(s, p, day, d) // 旬のずれは、入庫の量にも入れる

	promo := g.promotions[p][d]
	onPromotion := promo.lift > 0
	price := float64(float64(product.BasePrice) * revision)
	price = float64(price * regionPriceLevel[store.RegionID])

	expected = float64(expected * g.storeShock[s][d]) // 店の日ごとの揺れは、入庫の量に入れない（前もって読めない）
	if product.CategoryID == categoryDrink {
		expected = float64(expected * g.drinkHeat[store.RegionID-1][d]) // その日の暑さも、入庫の量に入れない
	}
	if onPromotion {
		expected = float64(expected * promo.lift)
		price = float64(price * (1 - promo.discount))
	}
	if g.rng.Float64() < demandSurge {
		expected = float64(expected*4) + 3
	}

	stockedOut := stock == 0
	if !stockedOut {
		units = min(g.sample(expected), stock)
	}
	yen := max(int(math.Round(price)), 1)
	g.data.Sales = append(g.data.Sales, Sale{
		Date: day.Date, StoreID: store.ID, ProductID: product.ID,
		Units: units, Price: yen, Amount: units * yen, OnPromotion: onPromotion,
	})
	g.data.Inventory = append(g.data.Inventory, Inventory{
		Date: day.Date, StoreID: store.ID, ProductID: product.ID,
		StockEnd: stock - units, Received: received, StockedOut: stockedOut,
	})
	return units, units * yen
}

// closeStore は、店舗 s の 1 日の、時間帯別の売上と客数の行を足す。total は、行事の商品を除いた売上。
func (g *generator) closeStore(s int, day Day, d, total int) {
	store := storeSpecs[s]
	g.addHourly(day, store, total+g.events.amount[s][d]) // 客数は、行事の商品では変えない（会員の来店の数字を変えないため）
	spend := float64(store.spend * g.between(0.95, 1.05))
	g.data.StoreDays = append(g.data.StoreDays, StoreDay{
		Date: day.Date, StoreID: store.ID, Customers: int(math.Round(float64(total) / spend)),
	})
}

// priceRevision は、四半期ごとの価格の改定の倍率。
func (g *generator) priceRevision(day time.Time) float64 {
	quarter := ((day.Year()-g.config.From.Year())*12 + int(day.Month()-g.config.From.Month())) / 3
	return 1 + float64(0.005*float64(quarter))
}

// planned は、店舗 s・商品 p の、日 day（データの index 日目）の需要の見込み。入庫の量を決めるのに使う
// （販促・店の日ごとの揺れ・その日の暑さは入れない）。データの先の日は、最後の月の旬のずれを使う。
func (g *generator) planned(s, p int, day Day, index int) float64 {
	store, product := storeSpecs[s], g.data.Products[p]
	storeScale := float64(store.scale * regionScale[store.RegionID])
	expected := float64(g.baseDemand[p] * storeScale)
	expected = float64(expected * g.preference[store.RegionID-1][product.CategoryID-1])
	expected = float64(expected * g.calendarFactor(product.CategoryID, day, index))
	month := g.monthOfDay[min(index, len(g.monthOfDay)-1)]
	return float64(expected * g.monthShift[product.CategoryID-1][month])
}

// orderTarget は、入荷の日 day（index 日目）に、朝の在庫を何個にするか。次の入庫までの見込みの 1.25 倍 ＋ 4。
func (g *generator) orderTarget(s, p int, pattern []int, day Day, index int) int {
	need := float64(g.planned(s, p, day, index) * float64(daysToNextDelivery(pattern, day.DayOfWeek)))
	return int(float64(need*safetyStock)) + 4
}

// stockEnd は、index 日目の終わりの在庫。行は、日 → 店舗 → 商品の順に並んでいる。
func (g *generator) stockEnd(s, p, index int) int {
	return g.data.Inventory[(index*len(storeSpecs)+s)*len(g.data.Products)+p].StockEnd
}

// stockAtArrival は、ordered 日目の終わりに発注するときの、arrives 日目の朝の在庫の見込み。
// その日の終わりの在庫 stock から、間の日の見込みを引く（0 より下にはしない）。入庫の間隔（2 日以上）が入荷までの日数より短くないので、
// 間に届く発注は無い。
func (g *generator) stockAtArrival(s, p, stock, ordered, arrives int) int {
	left := float64(stock)
	for k := ordered + 1; k < arrives; k++ {
		left -= g.planned(s, p, g.dayAt(k), k)
	}
	return max(0, int(math.Round(left)))
}

// dayAt は、データの index 日目。最後の日より先の日も、同じ決まりで作る（まだ届いていない発注の入荷の日）。
func (g *generator) dayAt(index int) Day {
	if index < len(g.data.Days) {
		return g.data.Days[index]
	}
	return dayOf(g.data.Days[len(g.data.Days)-1].Date.AddDate(0, 0, index-len(g.data.Days)+1))
}

// leadDays は、カテゴリの入荷までの日数（決めていなければ 1 日）。
func (g *generator) leadDays(categoryID int) int {
	if days := g.config.LeadDays[categoryID]; days > 0 {
		return days
	}
	return 1
}

// makeOpenOrders は、最後の日までに出して、まだ届いていない発注（入荷の日が最後の日より後）を足し、発注を発注日の順に並べる
// （docs/adr/0066-order-lead-time.md）。数は simulateSales の発注と同じ決まり。届くかはまだ分からないので、乱数は引かない。
func (g *generator) makeOpenOrders() {
	last := len(g.data.Days) - 1
	for s := range storeSpecs {
		for p, product := range g.data.Products {
			for ordered := max(last+1-g.leadDays(product.CategoryID), 0); ordered <= last; ordered++ {
				g.order(s, p, g.stockEnd(s, p, ordered), ordered)
			}
		}
	}
	slices.SortStableFunc(g.data.PurchaseOrders, func(a, b PurchaseOrder) int { return a.OrderedOn.Compare(b.OrderedOn) })
}

// order は、店舗 s・商品 p の、ordered 日目の終わりに出す発注を足す。stock は、その日の終わりの在庫。
// 入荷の日が、入庫の曜日でないときと、在庫が足りているときは、出さない。
func (g *generator) order(s, p, stock, ordered int) {
	product := g.data.Products[p]
	pattern := deliveryPattern(s, product.CategoryID)
	arrives := ordered + g.leadDays(product.CategoryID)
	day := g.dayAt(arrives)
	if !slices.Contains(pattern, day.DayOfWeek) {
		return
	}
	target := g.orderTarget(s, p, pattern, day, arrives)
	if base := g.stockAtArrival(s, p, stock, ordered, arrives); target > base {
		g.data.PurchaseOrders = append(g.data.PurchaseOrders, PurchaseOrder{
			OrderedOn: g.data.Days[ordered].Date, StoreID: storeSpecs[s].ID, ProductID: product.ID,
			ArrivesOn: day.Date, Units: target - base,
		})
	}
}

// makeLeadTimes は、商品ごとの入荷までの日数を作る（カテゴリで決まる。乱数は使わない）。
func (g *generator) makeLeadTimes() {
	for _, product := range g.data.Products {
		g.data.LeadTimes = append(g.data.LeadTimes, LeadTime{ProductID: product.ID, Days: g.leadDays(product.CategoryID)})
	}
}

// 1 日の売上を時間帯に分ける。合計は、1 日の売上と一致させる
func (g *generator) addHourly(day Day, store storeSpec, total int) {
	var weights [len(hourProfile)]float64
	sum, peak := 0.0, 0
	for i, base := range hourProfile {
		hour := i + 8
		weight := float64(base * g.between(0.9, 1.1))
		if store.LocationType == "station" && hour >= 17 && hour <= 20 {
			weight = float64(weight * 1.3) // 駅前は夕方が強い
		}
		if store.LocationType == "suburb" && day.DayOfWeek >= 6 && hour >= 11 && hour <= 14 {
			weight = float64(weight * 1.4) // 郊外は土日の昼が強い
		}
		weights[i] = weight
		sum += weight
		if weight > weights[peak] {
			peak = i
		}
	}

	var amounts [len(hourProfile)]int
	rest := total
	for i, weight := range weights {
		amounts[i] = int(float64(float64(total)*weight) / sum)
		rest -= amounts[i]
	}
	amounts[peak] += rest // 切り捨てた分は、いちばん多い時間に足す

	for i, amount := range amounts {
		g.data.Hourly = append(g.data.Hourly, HourlySale{Date: day.Date, StoreID: store.ID, Hour: i + 8, Amount: amount})
	}
}

type regular struct {
	id         int
	registered time.Time
	weight     float64 // 来る回数の多さ
}

// 会員。よく来る人と、たまに来る人がいる。行く店は、1 人に 1 つ
func (g *generator) makeMembers() {
	g.regulars = make([][]regular, len(storeSpecs))
	span := len(g.data.Days)
	for id := 1; id <= g.config.Members; id++ {
		// 8 割はデータの期間より前に登録している
		registered := g.config.From.AddDate(0, 0, -1-g.rng.IntN(730))
		if g.rng.Float64() < 0.2 {
			registered = g.config.From.AddDate(0, 0, g.rng.IntN(span))
		}
		store := g.rng.IntN(len(storeSpecs))
		u := g.rng.Float64()
		g.regulars[store] = append(g.regulars[store], regular{id, registered, 0.2 + float64(u*u*u*5)})
		g.data.Members = append(g.data.Members, Member{ID: id, RegisteredOn: registered})
	}

	g.registered = make([]int, len(storeSpecs))
	g.cumulative = make([][]float64, len(storeSpecs))
	for s, list := range g.regulars {
		slices.SortStableFunc(list, func(a, b regular) int { return a.registered.Compare(b.registered) })
		total := 0.0
		for _, member := range list {
			total += member.weight
			g.cumulative[s] = append(g.cumulative[s], total)
		}
	}
}

func (g *generator) makeVisits() {
	g.data.Visits = make([]Visit, 0, int(float64(len(g.data.StoreDays))*320*memberShare))
	for _, row := range g.data.StoreDays {
		g.addVisits(row, 0)
	}
}

// addVisits は、店舗の 1 日の客数から、会員の来店の行を足す。番号は、lastID と、もう足した行の次から。日付の順に呼ぶ。
func (g *generator) addVisits(row StoreDay, lastID int) {
	s := row.StoreID - 1
	for g.registered[s] < len(g.regulars[s]) && !g.regulars[s][g.registered[s]].registered.After(row.Date) {
		g.registered[s]++
	}
	if g.registered[s] == 0 {
		return
	}
	visits := int(float64(float64(row.Customers)*memberShare) + g.rng.Float64())
	eligible := g.cumulative[s][:g.registered[s]]
	for range visits {
		at := sort.SearchFloat64s(eligible, float64(g.rng.Float64()*eligible[len(eligible)-1]))
		at = min(at, len(eligible)-1)
		g.data.Visits = append(g.data.Visits, Visit{
			ID: lastID + len(g.data.Visits) + 1, MemberID: g.regulars[s][at].id, Date: row.Date, StoreID: row.StoreID,
			Amount: int(math.Round(float64(storeSpecs[s].spend * g.between(0.4, 1.6)))),
		})
	}
}
