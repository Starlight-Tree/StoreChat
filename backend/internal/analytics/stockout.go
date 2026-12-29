package analytics

import (
	"cmp"
	"slices"
	"time"
)

// 欠品リスクが高い組の内訳（docs/adr/0081-ask-about-stockout-risk.md）。組と並びは、発注点の一覧の「高」と同じ。
// 理由は、記録を数えて分けるだけで、原因の証明ではない。

const (
	// StockoutRows は、答えに並べる商品の最大。件数は全部を数える。
	StockoutRows = 5
	// RecentDays は、届かなかった入庫と、売れ方を見る日数（最後の日を含む）。UsualDays は、売れ方を比べる、その前の日数。
	RecentDays = 7
	UsualDays  = 28
	// FastRatio は、「いつもより速く売れた」とみなす倍率。置いた値で、出典はない。
	FastRatio = 1.2
)

// StockoutReason は、欠品リスクが高い理由。API の値と同じ文字。
type StockoutReason string

const (
	MissedDelivery StockoutReason = "missed_delivery" // 直近の、届くはずの入庫が届かなかった
	SellingFast    StockoutReason = "selling_fast"    // いつもより速く売れた
	LittleMargin   StockoutReason = "little_margin"   // どちらでもない。在庫に余裕がない
)

// ReasonOf は、理由を 1 つに決める。missed は届かなかった数、week と usual は、直近と、その前の、1 日あたりの販売数。
// 前の期間に売れていない商品は、比べられないので、速いとはみなさない。
func ReasonOf(missed int, week, usual float64) StockoutReason {
	switch {
	case missed > 0:
		return MissedDelivery
	case usual > 0 && week >= usual*FastRatio:
		return SellingFast
	default:
		return LittleMargin
	}
}

// StockoutItem は、欠品リスクが高い、店舗 × 商品の 1 組。
type StockoutItem struct {
	ReorderRow
	Category    string
	OrderBy     time.Time // 発注の期限。次に発注できる入庫の日 − 入荷までの日数
	Reason      StockoutReason
	MissedUnits int       // 直近に届くはずで、届かなかった数
	MissedOn    time.Time // そのうち、いちばん新しい入荷の日。無ければゼロの日付
	WeekUnits   float64   // 直近の、1 日あたりの販売数
	UsualUnits  float64   // その前の、1 日あたりの販売数
}

// RunsOutOn は、予測どおりに売れて在庫が切れる日（届く予定を足しながら 1 日ずつ引く）。次に発注できる入庫の前の日までに切れなければ、ゼロの日付。
func (i StockoutItem) RunsOutOn() time.Time {
	day := ProjectArrivals(i.Stock, i.Arrivals, i.Forecast).RunsOutDay
	if day == 0 {
		return time.Time{}
	}
	return i.NextOrderableDelivery.AddDate(0, 0, day-1-len(i.Forecast)) // Forecast の最後が、次に発注できる入庫の前の日
}

// StockoutView は、答えの切り口。API と AI の道具の値と同じ文字。
type StockoutView string

const (
	ByProduct  StockoutView = "products"
	ByReason   StockoutView = "reasons"
	ByStore    StockoutView = "stores"
	ByDeadline StockoutView = "deadlines"
)

// StockoutRiskReport は、欠品リスクが高い組の全部。
type StockoutRiskReport struct {
	AsOf      time.Time      // 今の在庫の日（予測を作った日。ふだんは、データの最後の日）
	View      StockoutView   // 答えの切り口。チャットが決める
	StoreName string         // 1 店舗だけの答えなら、その名前
	Items     []StockoutItem // 機会ロスの見込みの大きい順（発注点の一覧と同じ並び）
}

// StockoutReasonCount は、理由ごとの件数と、例（機会ロスのいちばん大きい 1 件）。
type StockoutReasonCount struct {
	Reason  StockoutReason
	Count   int
	Example StockoutItem
}

// Reasons は、理由ごとの件数。決まった順で、0 件の理由は入れない。
func (r StockoutRiskReport) Reasons() []StockoutReasonCount {
	var counts []StockoutReasonCount
	for _, reason := range []StockoutReason{MissedDelivery, SellingFast, LittleMargin} {
		count := StockoutReasonCount{Reason: reason}
		for _, item := range r.Items {
			if item.Reason != reason {
				continue
			}
			if count.Count == 0 {
				count.Example = item
			}
			count.Count++
		}
		if count.Count > 0 {
			counts = append(counts, count)
		}
	}
	return counts
}

// StockoutStore は、店舗ごとの件数と、機会ロスの見込みの合計（円）。
type StockoutStore struct {
	ID        int
	Name      string
	Count     int
	LostSales int
}

// Stores は、店舗ごとの件数。件数の多い順（同じなら機会ロスの大きい順、それも同じなら店舗の番号の順）。
func (r StockoutRiskReport) Stores() []StockoutStore {
	var stores []StockoutStore
	for _, item := range r.Items {
		i := slices.IndexFunc(stores, func(store StockoutStore) bool { return store.ID == item.StoreID })
		if i < 0 {
			i = len(stores)
			stores = append(stores, StockoutStore{ID: item.StoreID, Name: item.StoreName})
		}
		stores[i].Count++
		stores[i].LostSales += item.LostSales
	}
	slices.SortFunc(stores, func(a, b StockoutStore) int {
		return cmp.Or(b.Count-a.Count, b.LostSales-a.LostSales, a.ID-b.ID)
	})
	return stores
}

// CategoryCount は、カテゴリごとの件数。
type CategoryCount struct {
	Name  string
	Count int
}

// StockoutDeadline は、発注の期限ごとの件数・届く日・機会ロスの見込みの合計（円）・カテゴリ（件数の多い順）。
type StockoutDeadline struct {
	OrderBy    time.Time
	Deliveries []time.Time
	Count      int
	LostSales  int
	Categories []CategoryCount
}

// Deadlines は、発注の期限ごとの件数。期限の早い順。
func (r StockoutRiskReport) Deadlines() []StockoutDeadline {
	var deadlines []StockoutDeadline
	for _, item := range r.Items {
		i := slices.IndexFunc(deadlines, func(d StockoutDeadline) bool { return d.OrderBy.Equal(item.OrderBy) })
		if i < 0 {
			i = len(deadlines)
			deadlines = append(deadlines, StockoutDeadline{OrderBy: item.OrderBy})
		}
		deadline := &deadlines[i]
		deadline.Count++
		deadline.LostSales += item.LostSales
		if !slices.ContainsFunc(deadline.Deliveries, item.NextOrderableDelivery.Equal) {
			deadline.Deliveries = append(deadline.Deliveries, item.NextOrderableDelivery)
		}
		c := slices.IndexFunc(deadline.Categories, func(category CategoryCount) bool { return category.Name == item.Category })
		if c < 0 {
			c = len(deadline.Categories)
			deadline.Categories = append(deadline.Categories, CategoryCount{Name: item.Category})
		}
		deadline.Categories[c].Count++
	}
	for _, deadline := range deadlines {
		slices.SortFunc(deadline.Deliveries, time.Time.Compare)
		slices.SortStableFunc(deadline.Categories, func(a, b CategoryCount) int { return b.Count - a.Count })
	}
	slices.SortFunc(deadlines, func(a, b StockoutDeadline) int { return a.OrderBy.Compare(b.OrderBy) })
	return deadlines
}
