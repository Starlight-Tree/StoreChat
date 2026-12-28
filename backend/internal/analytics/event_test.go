package analytics_test

import (
	"math"
	"testing"

	"storechat/internal/analytics"
)

// T-640: 間に合う入庫は、行事の日か、それより前の最後の入庫の日。発注の期限は、その日から入荷までの日数をさかのぼる（docs/adr/0079-event-order-deadline.md）。
// 最後の日は 2026-11-30（月）。日は、最後の日の何日後かで表す
func TestScheduleEventCountsBackFromTheLastDeliveryInTime(t *testing.T) {
	for _, c := range []struct {
		name                    string
		event                   int
		weekdays                []int
		delivery, next, orderBy int
	}{
		{"冬至 12/22（火）、月・木", 22, []int{1, 4}, 21, 24, 14},
		{"冬至、火・金（行事の日の朝に届く）", 22, []int{2, 5}, 22, 25, 15},
		{"クリスマス 12/24（木）、月・木", 24, []int{1, 4}, 24, 28, 17},
		{"クリスマス、火・金", 24, []int{2, 5}, 22, 25, 15},
		{"クリスマス、月・水・土", 24, []int{1, 3, 6}, 23, 26, 16},
		{"間に合う入庫が、もう済んだ（行事は 12/2 水、入庫は月・木）", 2, []int{1, 4}, 0, 3, -7},
	} {
		got, ok := analytics.ScheduleEvent(*day("2026-11-30"), c.event, c.weekdays, 7)
		if !ok || got.Delivery != c.delivery || got.Next != c.next || got.OrderBy != c.orderBy {
			t.Errorf("%s: %+v %v（入庫 %d・次の入庫 %d・期限 %d のはず）", c.name, got, ok, c.delivery, c.next, c.orderBy)
		}
	}
	if _, ok := analytics.ScheduleEvent(*day("2026-11-30"), 22, nil, 7); ok {
		t.Error("入庫の予定がないのに、期限が出ました")
	}
}

// T-641: 要る数は、間に合う入庫の日から次の入庫の前の日までの二乗和。足りない見込みは、要る数から、入庫の朝に残る在庫と、その日までに届く発注済みの数を引く
func TestNeedForEventComparesTheDemandWithWhatWillBeThere(t *testing.T) {
	// 1〜3 日目は 1 日 2 個、4 日目（入庫の日）は 10 個、5 日目（行事の日）は 30 個、6 日目（次の入庫の日）は 5 個。95% 点は、4 日目 13 個・5 日目 34 個
	daily, upper := []float64{2, 2, 2, 10, 30, 5}, []float64{3, 3, 3, 13, 34, 9}
	schedule := analytics.EventSchedule{Delivery: 4, Next: 6}
	for _, c := range []struct {
		name               string
		stock              int
		arrivals           []int
		onOrder, shortfall int
	}{
		{"在庫も発注もない", 0, nil, 0, 45},                                // 40 ＋ √(3² ＋ 4²) ＝ 45
		{"在庫は、間の日に売れて減る", 10, nil, 0, 41},                          // 10 − 6 ＝ 4 個が残る
		{"入庫の日に届く発注済みを引く", 0, []int{0, 0, 0, 30, 0, 0}, 30, 15},    //
		{"間に届いた数も、入庫の日まで売れる", 0, []int{0, 10, 0, 30, 0, 0}, 40, 9}, // 10 − 4 ＝ 6 個が残る
		{"行事に間に合わない入庫は数えない", 0, []int{0, 0, 0, 0, 0, 99}, 0, 45},   //
		{"足りている", 0, []int{0, 0, 0, 45, 0, 0}, 45, 0},              //
		{"間の日の不足は、繰り越さない", 1, []int{0, 0, 0, 40, 0, 0}, 40, 5},     // 1 個は 1 日目に売り切れる
	} {
		got := analytics.NeedForEvent(c.stock, c.arrivals, daily, upper, schedule)
		if math.Abs(got.Needed-45) > 1e-9 || got.OnOrder != c.onOrder || got.Shortfall != c.shortfall {
			t.Errorf("%s: %+v（要る数 45・発注済み %d・足りない見込み %d のはず）", c.name, got, c.onOrder, c.shortfall)
		}
	}
	// 間に合う入庫がもう済んでいれば、明日から次の入庫の前の日まで。今の在庫だけで見る。予測の先の日は数えない
	if got := analytics.NeedForEvent(12, nil, daily, upper, analytics.EventSchedule{Delivery: 0, Next: 4}); got.Needed != 7.7 || got.Shortfall != 0 {
		t.Errorf("入庫が済んだ行事: %+v（6 ＋ √3 ＝ 7.7 個・足りる のはず）", got)
	}
	if got := analytics.NeedForEvent(0, nil, daily, upper, analytics.EventSchedule{Delivery: 6, Next: 9}); got.Needed != 9 {
		t.Errorf("予測の終わりをまたぐ行事: %+v（6 日目の 9 個だけのはず）", got)
	}
}
