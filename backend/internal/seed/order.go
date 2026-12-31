package seed

import (
	"math"
	"slices"
)

// 入庫の曜日と、発注の数（docs/adr/0066-order-lead-time.md）

// 入庫する曜日（1 が月曜）。週 2〜3 回
var deliveryPatterns = [][]int{{1, 4}, {2, 5}, {1, 3, 6}}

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
