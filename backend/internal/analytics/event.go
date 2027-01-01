package analytics

import (
	"math"
	"slices"
	"time"
)

// 行事の発注の期限（docs/adr/0079-event-order-deadline.md）。行事の日が予測の 28 日に入ったら、行事の時期だけ扱う商品ごとに、
// 間に合う最後の入庫の日から期限をさかのぼり、その入庫で足りない見込みの数を出す。日は、予測を作った日（ふだんは、データの最後の日）の何日後かで数える。

// EventHorizon は、行事を見る先の日数（予測の長さ）。
const EventHorizon = 28

// EventRow は、足りない見込みの、行事 × 店舗 × 商品の 1 組。
type EventRow struct {
	EventName   string
	EventDate   time.Time
	StoreID     int
	StoreName   string
	ProductID   int
	ProductName string
	Delivery    time.Time // 間に合う入庫の日（行事の日か、それより前の、最後の入庫の日）
	OrderBy     time.Time // 発注の期限（間に合う入庫の日 − 入荷までの日数）
	DaysLeft    int       // 期限まであと何日（最後の日から数える。過ぎていれば 0 以下）
	Overdue     bool      // 期限を過ぎたか。最後の日の終わりには、その日の発注も済んでいるので、期限が最後の日なら過ぎている
	Needed      float64   // 要る数（小数 1 桁）
	Stock       int       // 今の在庫（予測を作った日の終わり。まだ扱っていなければ 0）
	OnOrder     int       // 間に合う入庫の日までに届く、発注済みの数
	Shortfall   int       // 足りない見込みの数
}

// EventReport は、行事の発注の期限の一覧。期限の早い順。
type EventReport struct {
	AsOf         time.Time // 今の在庫の日（予測を作った日。ふだんは、データの最後の日）
	StockThrough time.Time // 在庫のデータの最後の日。AsOf より新しければ、その日までの予測がまだできていない（docs/adr/0089-forecast-after-batch.md）
	Rows         []EventRow
}

// CompareEvents は、一覧の並び（slices.SortFunc 用）。期限の早い順。同じなら行事の日・商品・店舗の番号の順。
func CompareEvents(a, b EventRow) int {
	switch {
	case !a.OrderBy.Equal(b.OrderBy):
		return a.OrderBy.Compare(b.OrderBy)
	case !a.EventDate.Equal(b.EventDate):
		return a.EventDate.Compare(b.EventDate)
	case a.ProductID != b.ProductID:
		return a.ProductID - b.ProductID
	default:
		return a.StoreID - b.StoreID
	}
}

// EventSchedule は、行事に間に合う入庫・その次の入庫・発注の期限（どれも、最後の日の何日後か。済んでいれば 0 以下）。
type EventSchedule struct{ Delivery, Next, OrderBy int }

// ScheduleEvent は、最後の日 asOf の event 日後にある行事の、間に合う入庫と発注の期限を返す。weekdays は入庫の曜日（1 が月曜）、
// leadDays は入荷までの日数。入庫の予定がなければ false。
func ScheduleEvent(asOf time.Time, event int, weekdays []int, leadDays int) (EventSchedule, bool) {
	delivers := func(day int) bool {
		weekday := int(asOf.AddDate(0, 0, day).Weekday())
		if weekday == 0 {
			weekday = 7
		}
		return slices.Contains(weekdays, weekday)
	}
	delivery, next := event, event+1
	for ; !delivers(delivery); delivery-- {
		if event-delivery >= 7 { // 1 週間さかのぼっても無い
			return EventSchedule{}, false
		}
	}
	for !delivers(next) {
		next++
	}
	return EventSchedule{Delivery: delivery, Next: next, OrderBy: delivery - leadDays}, true
}

// EventNeed は、行事に要る数と、足りない見込み。
type EventNeed struct {
	Needed    float64
	OnOrder   int
	Shortfall int
}

// NeedForEvent は、間に合う入庫の日から次の入庫の前の日までの需要の 95% 点（発注点と同じ二乗和。RootSumSquare）と、
// その入庫の朝にある数（在庫 stock に、届く数 arrivals を足しながら、予測 daily を引いた残り ＋ その朝に届く数）を比べる。
// arrivals・daily・95% 点 upper は、最後の日の翌日からの同じ日の並び。間に合う入庫が済んでいれば、明日からの分を今の在庫で見る。
// 予測の終わりより先の日は、数えない。
func NeedForEvent(stock int, arrivals []int, daily, upper []float64, schedule EventSchedule) EventNeed {
	at := func(day int) int {
		if day >= 1 && day <= len(arrivals) {
			return arrivals[day-1]
		}
		return 0
	}
	have, onOrder := float64(stock), 0
	for day := 1; day < schedule.Delivery && day <= len(daily); day++ {
		have = math.Max(0, have+float64(at(day))-daily[day-1])
		onOrder += at(day)
	}
	have += float64(at(schedule.Delivery))
	onOrder += at(schedule.Delivery)

	to := min(schedule.Next-1, len(daily))
	from := min(max(schedule.Delivery, 1)-1, to)
	needed := RootSumSquare(daily[from:to], upper[from:min(to, len(upper))])
	return EventNeed{
		Needed: math.Round(needed*10) / 10, OnOrder: onOrder, Shortfall: max(0, int(math.Ceil(needed-have))),
	}
}
