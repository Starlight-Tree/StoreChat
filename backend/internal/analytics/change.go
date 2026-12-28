package analytics

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"time"
)

// 売上が動いた理由（docs/adr/0080-why-sales-changed.md）。売上の差を、決まった計算で分ける。原因の証明ではない。

// ErrNoComparison は、比べる期間のデータが無いことを表す。
var ErrNoComparison = errors.New("比べる期間のデータがありません")

// ChangeParts は、店舗とカテゴリの差を並べる数。
const ChangeParts = 3

// ほかの数字が「変わった」とみなす幅。置いた値で、出典はない
const (
	stockoutRateMoved = 0.005 // 欠品率。0.5 ポイント
	meanTempMoved     = 1.0   // 平均気温。1.0℃
)

// ChangeQuery は、売上の差の指定。1 つの月を、前の月か、前の年の同じ月と比べる。
type ChangeQuery struct {
	Store   *int       // 店舗。nil なら、見られる全部
	Month   *time.Time // 月。nil なら、データの最後の月
	Compare Comparison
}

// Traffic は、期間の売上額と客数。
type Traffic struct{ Sales, Customers int64 }

// Spend は、客単価。客数がなければ 0。
func (t Traffic) Spend() float64 {
	if t.Customers == 0 {
		return 0
	}
	return float64(t.Sales) / float64(t.Customers)
}

// Split は、売上の差を、客数の分と客単価の分に分けたもの（円）。
type Split struct{ Customers, Spend int64 }

// ChangePart は、店舗かカテゴリ 1 つの、今と前の売上額。
type ChangePart struct {
	ID          int
	Name        string
	Now, Before int64
}

// Diff は、前との差。
func (p ChangePart) Diff() int64 { return p.Now - p.Before }

// DayKind は、日の種類。
type DayKind string

const (
	Weekend DayKind = "weekend" // 土日
	Holiday DayKind = "holiday" // 平日の祝日
	Weekday DayKind = "weekday" // 平日
)

// DaySales は、日の種類ごとの日数と、比べる期間の売上額。
type DaySales struct {
	Kind        DayKind
	Now, Before int
	SalesBefore int64
}

// DayCount は、日の種類ごとの、今と前の日数。
type DayCount struct {
	Kind        DayKind
	Now, Before int
}

// DayChange は、日数の違いの分（円）と、日数が違う種類。
type DayChange struct {
	Effect int64
	Days   []DayCount
}

// Shift は、売上のほかの数字の、今と前。Moved は、決めた幅より変わったか。
type Shift struct {
	Now, Before float64
	Moved       bool
}

// SalesChange は、売上の差と、その内訳。分けられないものは nil。
type SalesChange struct {
	From, To, CompareFrom, CompareTo time.Time
	Compare                          Comparison
	StoreName                        string // 店舗を 1 つに絞ったときの名前。なければ空
	Now, Before                      Traffic
	Split                            *Split
	Stores                           []ChangePart // 店舗を 1 つに絞ったときは nil
	Categories                       []ChangePart
	Calendar                         *DayChange
	StockoutRate, MeanTemp           *Shift
}

// Diff は、売上の差。
func (c SalesChange) Diff() int64 { return c.Now.Sales - c.Before.Sales }

// SplitChange は、売上の差を、客数の分と客単価の分に分ける。客数の分 =（今の客数 − 前の客数）× 前の客単価。
// 客単価の分は残りなので、2 つを足すと、差と一致する。前の客数がなければ、分けられない。
func SplitChange(now, before Traffic) (customers, spend int64, ok bool) {
	if before.Customers == 0 {
		return 0, 0, false
	}
	perCustomer := float64(before.Sales) / float64(before.Customers)
	customers = int64(math.Round(float64(now.Customers-before.Customers) * perCustomer))
	return customers, now.Sales - before.Sales - customers, true
}

// CalendarChange は、日数の違いの分を、日数の差 × 比べる期間の、その種類の日の 1 日あたりの売上で数える。
// 比べる期間に平日の祝日がなければ、祝日は平日として数える。日数が同じか、1 日あたりの売上が分からなければ nil。
func CalendarChange(days []DaySales) *DayChange {
	days = slices.Clone(days)
	if holiday := slices.IndexFunc(days, func(d DaySales) bool { return d.Kind == Holiday && d.Before == 0 }); holiday >= 0 {
		if weekday := slices.IndexFunc(days, func(d DaySales) bool { return d.Kind == Weekday }); weekday >= 0 {
			days[weekday].Now += days[holiday].Now
			days = slices.Delete(days, holiday, holiday+1)
		}
	}
	change, effect := DayChange{}, 0.0
	for _, day := range days {
		if day.Now == day.Before {
			continue
		}
		if day.Before == 0 {
			return nil
		}
		effect += float64(day.Now-day.Before) * float64(day.SalesBefore) / float64(day.Before)
		change.Days = append(change.Days, DayCount{Kind: day.Kind, Now: day.Now, Before: day.Before})
	}
	if len(change.Days) == 0 {
		return nil
	}
	change.Effect = int64(math.Round(effect))
	return &change
}

// LargestChanges は、差の大きい順（絶対値。同じなら番号の順）に、n 個まで返す。差のないものは入れない。
func LargestChanges(parts []ChangePart, n int) []ChangePart {
	moved := slices.DeleteFunc(slices.Clone(parts), func(p ChangePart) bool { return p.Diff() == 0 })
	slices.SortFunc(moved, func(a, b ChangePart) int {
		return cmp.Or(cmp.Compare(magnitude(b.Diff()), magnitude(a.Diff())), cmp.Compare(a.ID, b.ID))
	})
	return moved[:min(len(moved), n)]
}

// ShareOf は、parts の差の合計が、全体の差 total に占める割合。
// 逆向きのものがあるか、全体の差を超えるときは、割合として読めないので nil。
func ShareOf(parts []ChangePart, total int64) *float64 {
	var sum int64
	for _, part := range parts {
		if (part.Diff() < 0) != (total < 0) {
			return nil
		}
		sum += part.Diff()
	}
	if total == 0 || len(parts) == 0 || magnitude(sum) > magnitude(total) {
		return nil
	}
	share := float64(sum) / float64(total)
	return &share
}

// StockoutShift は、欠品率の今と前。
func StockoutShift(now, before float64) *Shift {
	return &Shift{Now: now, Before: before, Moved: math.Abs(now-before) >= stockoutRateMoved}
}

// TempShift は、平均気温（℃）の今と前。
func TempShift(now, before float64) *Shift {
	return &Shift{Now: now, Before: before, Moved: math.Abs(now-before) >= meanTempMoved}
}

func magnitude(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}
