package seed

// 固定のデータ（11/30 まで）の続きを、1 日ずつ作る（docs/adr/0090-daily-synthetic-data.md）。
//
// 前からの日には触らない。日ごとに、日付から決めた別の乱数の並びを使うので、1 日ずつ足しても、まとめて足しても、同じになる。

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"time"
)

const (
	promotionChance = 8.0 / 12 // 1 つの商品が、1 か月に販促をする確率。年に 8 回になる
	promotionDays   = 7

	// 気温の、平年値とのずれ。3 年分の観測値を測った値（4 地域の平均）
	weatherMean   = 1.3  // ℃
	weatherSD     = 2.5  // ℃
	weatherRho    = 0.7  // 次の日との相関
	weatherShared = 0.76 // 4 地域が一緒に動く部分の割合（地域どうしの相関）
)

// Pair は、店舗 × 商品。
type Pair struct{ StoreID, ProductID int }

// State は、次の日を作るのに、前の日から引き継ぐもの。
type State struct {
	Last      time.Time       // 最後の日
	Stock     map[Pair]int    // その日の終わりの在庫（行がある組だけ。行事の商品は、扱っている間だけ）
	Open      []PurchaseOrder // その日までに出して、まだ届いていない発注
	Deviation map[int]int     // 地域 → その日の気温の、平年値とのずれ（0.1℃ 単位）
	LastVisit int             // 来店の番号の、最後
}

// StateOf は、data の最後の日の State。
func StateOf(data *Dataset) State {
	state := State{Last: data.Days[len(data.Days)-1].Date, Stock: map[Pair]int{}, Deviation: map[int]int{}}
	for _, row := range data.Inventory {
		if row.Date.Equal(state.Last) {
			state.Stock[Pair{row.StoreID, row.ProductID}] = row.StockEnd
		}
	}
	for _, order := range data.PurchaseOrders {
		if order.ArrivesOn.After(state.Last) {
			state.Open = append(state.Open, order)
		}
	}
	for _, row := range data.Weather {
		if row.Date.Equal(state.Last) {
			state.Deviation[row.RegionID] = row.MeanTenths - row.NormalTenths
		}
	}
	for _, visit := range data.Visits {
		state.LastVisit = max(state.LastVisit, visit.ID)
	}
	return state
}

// Daily は、config のデータの続きを作る。
type Daily struct {
	g        *generator
	products []Product // 行事の商品を除く
	base     int       // 固定のデータの日数
	normals  map[weatherKey]int
	shift    [][]float64 // カテゴリ × 固定のデータの次の月からの、旬のずれ（対数）。年の終わりまで作ってある
	level    []float64   // カテゴリごとの、shift の最後の月の、ずれの元の値（翌月とつながる）
}

// NewDaily は、固定のデータを作り直して、商品の人気・地域の好み・会員の行く店など、日によらないものを取り出す。
func NewDaily(config Config) *Daily {
	g := generate(config)
	d := &Daily{g: g, products: g.data.Products, base: len(g.data.Days), normals: map[weatherKey]int{}, level: g.lastLevel}
	if config.Events {
		d.products = d.products[:len(d.products)-len(eventSpecs)]
	}
	byKey, err := readWeather(weatherFile)
	if err != nil {
		panic(err) // generate が、同じファイルを読めている
	}
	for key, row := range byKey {
		d.normals[normalKey(key.date, key.region)] = row.NormalTenths
	}
	d.shift = make([][]float64, len(categories))
	g.data = &Dataset{Days: g.data.Days} // 作った行は、もう要らない
	return d
}

// normalKey は、平年値を引く鍵。平年値は、どの年も同じなので、うるう年の同じ月日にそろえる。
func normalKey(date time.Time, region int) weatherKey {
	return weatherKey{time.Date(2024, date.Month(), date.Day(), 0, 0, 0, 0, time.UTC), region}
}

// monthStream は、その月の乱数の並び。dayStream は、その日の乱数の並び。
func (d *Daily) monthStream(month time.Time) *rand.Rand {
	return rand.New(rand.NewPCG(d.g.config.Seed, uint64(month.Year()*100+int(month.Month()))))
}

func (d *Daily) dayStream(day time.Time) *rand.Rand {
	return rand.New(rand.NewPCG(d.g.config.Seed, uint64((day.Year()*100+int(day.Month()))*100+day.Day())))
}

// Next は、state の次の日の行と、その日の終わりの State を返す。祝日の一覧に無い年の日は、作らずにエラーにする。
func (d *Daily) Next(state State) (*Dataset, State, error) {
	g := d.g
	date := state.Last.AddDate(0, 0, 1)
	index := int(date.Sub(g.config.From).Hours() / 24)
	if index < d.base {
		return nil, state, fmt.Errorf("%s は、固定のデータの中の日です", date.Format(time.DateOnly))
	}
	if !holidaysListed(date.Year()) {
		return nil, state, fmt.Errorf("%d 年の祝日が一覧に無いので、%s を足せません（internal/seed/catalog.go に、祝日と行事の日を足す）",
			date.Year(), date.Format(time.DateOnly))
	}

	d.reach(index)
	today := g.data.Days[index]
	g.data = &Dataset{Seed: g.config.Seed, Products: d.products, Days: g.data.Days}
	g.rng = d.dayStream(date)
	next := State{Last: date, Stock: make(map[Pair]int, len(state.Stock)), LastVisit: state.LastVisit}

	if err := d.addWeather(state, &next, date, index); err != nil {
		return nil, state, err
	}
	for s := range storeSpecs {
		g.storeShock[s][index] = dailyShock(g.rng)
		g.events.amount[s][index] = 0
	}

	arriving := map[Pair]map[int]int{} // 店舗 × 商品 → 入荷の日 → 数
	for _, order := range state.Open {
		pair := Pair{order.StoreID, order.ProductID}
		if arriving[pair] == nil {
			arriving[pair] = map[int]int{}
		}
		arriving[pair][int(order.ArrivesOn.Sub(g.config.From).Hours()/24)] = order.Units
		if order.ArrivesOn.After(date) {
			next.Open = append(next.Open, order)
		}
	}
	d.sellEvents(state, &next, arriving, index)
	if err := d.sellProducts(state, &next, arriving, today, index); err != nil {
		return nil, state, err
	}
	for _, row := range g.data.StoreDays {
		g.addVisits(row, state.LastVisit)
	}
	next.LastVisit += len(g.data.Visits)
	next.Open = append(next.Open, g.data.PurchaseOrders...)

	rows := *g.data
	rows.Products, rows.Days = nil, []Day{today}
	return &rows, next, nil
}

// holidaysListed は、祝日の一覧に、その年の分があるか。
func holidaysListed(year int) bool {
	return holidays[fmt.Sprintf("%d-01-01", year)] // 元日は、どの年にもある
}

// reach は、日ごと・月ごとの値を、index 日目と、その日に出す発注の入荷の日（1 週間先まで）の分まで用意する。
func (d *Daily) reach(index int) {
	g := d.g
	for len(g.data.Days) <= index+eventLeadDays {
		at := len(g.data.Days)
		day := g.dayAt(at)
		first := time.Date(day.Date.Year(), day.Date.Month(), 1, 0, 0, 0, 0, time.UTC)
		month := (first.Year()-g.config.From.Year())*12 + int(first.Month()-g.config.From.Month())
		if at == d.base || day.Date.Day() == 1 {
			d.startMonth(first, month)
		}
		g.data.Days = append(g.data.Days, day)
		g.monthOfDay = append(g.monthOfDay, month)
		for s := range storeSpecs {
			g.storeShock[s] = append(g.storeShock[s], 0) // その日を作るときに決める
			g.events.amount[s] = append(g.events.amount[s], 0)
		}
		for r := range regions {
			g.drinkHeat[r] = append(g.drinkHeat[r], 0)
		}
	}
}

// startMonth は、first から始まる月（データの最初の月から数えて month 番目）の、旬のずれと販促を決める。
// どちらも月ごとの並びから取るので、月の途中で変わらない。
func (d *Daily) startMonth(first time.Time, month int) {
	g := d.g
	if month >= len(g.monthShift[0]) { // 固定のデータが月の途中で終わっていれば、その月の旬のずれは、もうある
		if len(d.shift[0]) == 0 {
			d.nextShifts(first)
		}
		for c := range categories {
			g.monthShift[c] = append(g.monthShift[c], math.Exp(d.shift[c][0]))
			d.shift[c] = d.shift[c][1:]
		}
	}

	rng := d.monthStream(first)
	for range categories {
		rng.NormFloat64() // 旬のずれの分（nextShifts）
	}
	start := int(first.Sub(g.config.From).Hours() / 24)
	days := first.AddDate(0, 1, -1).Day()
	for p := range d.products {
		g.promotions[p] = append(g.promotions[p], make([]promotion, start+days-len(g.promotions[p]))...)
		planned, from := rng.Float64() < promotionChance, start+rng.IntN(days-promotionDays+1)
		promo := promotion{discount: 0.10 + float64(rng.Float64()*0.20), lift: 1.3 + float64(rng.Float64()*0.7)}
		for at := max(from, d.base); planned && at < from+promotionDays; at++ {
			g.promotions[p][at] = promo
		}
	}
}

// nextShifts は、first の月から年の終わりまでの、旬のずれを作る。翌月とつながる。
// 6 か月以上あれば、年の平均を 0 にして、年の水準を変えない（makeShocks と同じ）。
func (d *Daily) nextShifts(first time.Time) {
	for month := first; month.Year() == first.Year(); month = month.AddDate(0, 1, 0) {
		rng := d.monthStream(month)
		for c := range categories {
			d.level[c] = float64(monthShiftRho*d.level[c]) + float64(math.Sqrt(1-monthShiftRho*monthShiftRho)*rng.NormFloat64())
			d.shift[c] = append(d.shift[c], float64(monthShiftSD*d.level[c]))
		}
	}
	for _, shift := range d.shift {
		if len(shift) < 6 {
			continue
		}
		sum := 0.0
		for _, value := range shift {
			sum += value
		}
		for k := range shift {
			shift[k] -= sum / float64(len(shift))
		}
	}
}

// addWeather は、その日の気温を、平年値に、前の日とつながるずれを足して作る。
func (d *Daily) addWeather(state State, next *State, date time.Time, index int) error {
	g := d.g
	next.Deviation = make(map[int]int, len(regions))
	together := g.rng.NormFloat64()
	for r, region := range regions {
		before, ok := state.Deviation[region.ID]
		if !ok {
			return fmt.Errorf("%s の、地域 %d の気温がありません", state.Last.Format(time.DateOnly), region.ID)
		}
		normal, ok := d.normals[normalKey(date, region.ID)]
		if !ok {
			return fmt.Errorf("%s の、地域 %d の平年値がありません", date.Format("1/2"), region.ID)
		}
		e := float64(math.Sqrt(weatherShared)*together) + float64(math.Sqrt(1-weatherShared)*g.rng.NormFloat64())
		deviation := weatherMean + float64(weatherRho*(float64(before)/10-weatherMean)) + float64(weatherSD*math.Sqrt(1-weatherRho*weatherRho)*e)
		row := Weather{Date: date, RegionID: region.ID, NormalTenths: normal, MeanTenths: normal + int(math.Round(deviation*10))}
		g.data.Weather = append(g.data.Weather, row)
		g.drinkHeat[r][index] = temperatureEffect(categoryDrink, row.MeanTenths, row.NormalTenths)
		next.Deviation[region.ID] = row.MeanTenths - row.NormalTenths
	}
	return nil
}

// sellProducts は、行事の商品を除く全部の商品の、入庫・販売・発注を、店舗 → 商品の順に進める。
func (d *Daily) sellProducts(state State, next *State, arriving map[Pair]map[int]int, today Day, index int) error {
	g := d.g
	revision := g.priceRevision(today.Date)
	for s, store := range storeSpecs {
		total := 0
		for p, product := range d.products {
			pair := Pair{store.ID, product.ID}
			stock, ok := state.Stock[pair]
			if !ok {
				return fmt.Errorf("%s の、店舗 %d・商品 %d の在庫がありません", state.Last.Format(time.DateOnly), store.ID, product.ID)
			}
			received := 0
			if slices.Contains(deliveryPattern(s, product.CategoryID), today.DayOfWeek) && g.rng.Float64() >= deliveryFailure {
				received = arriving[pair][index]
			}
			stock += received
			units, amount := g.sell(s, p, today, index, revision, stock, received)
			total += amount
			next.Stock[pair] = stock - units
			g.order(s, p, stock-units, index)
		}
		g.closeStore(s, today, index, total)
	}
	g.data.Sales = append(g.data.Sales, g.events.sales...)
	g.data.Inventory = append(g.data.Inventory, g.events.inventory...)
	g.data.PurchaseOrders = append(g.data.PurchaseOrders, g.events.orders...)
	return nil
}

// sellEvents は、行事の商品の、入庫・販売・発注を、店舗 → 行事の順に進める。
func (d *Daily) sellEvents(state State, next *State, arriving map[Pair]map[int]int, index int) {
	g := d.g
	g.events.sales, g.events.inventory, g.events.orders = nil, nil, nil
	if !g.config.Events {
		return
	}
	for s, store := range storeSpecs {
		for e, spec := range eventSpecs {
			pair := Pair{store.ID, len(d.products) + e + 1}
			for _, text := range spec.dates {
				date, err := time.Parse(time.DateOnly, text)
				if err != nil {
					panic(err) // 一覧の書き間違い
				}
				plan := g.planEvent(s, spec, int(date.Sub(g.config.From).Hours()/24))
				if index < plan.start-eventLeadDays || index > plan.end {
					continue
				}
				stock, selling := 0, false
				if index > plan.start { // 扱う期間の初めは、前の年の残りを引き継がない
					stock, selling = state.Stock[pair]
				}
				if index >= plan.start {
					received := arriving[pair][index]
					if selling || received > 0 { // 最初の入庫の日から、売り場に並ぶ
						stock += received
						stock -= g.sellEvent(g.rng, s, pair.ProductID, spec, index, received, stock, plan.planned(index))
						next.Stock[pair] = stock
					}
				}
				if units := plan.order(index, stock, arriving[pair]); units > 0 {
					g.events.orders = append(g.events.orders, PurchaseOrder{
						OrderedOn: g.data.Days[index].Date, StoreID: store.ID, ProductID: pair.ProductID,
						ArrivesOn: g.dayAt(index + eventLeadDays).Date, Units: units,
					})
				}
			}
		}
	}
}
