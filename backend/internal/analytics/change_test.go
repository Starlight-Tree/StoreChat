package analytics_test

import (
	"reflect"
	"testing"

	"storechat/internal/analytics"
)

// T-671: 売上の差を、客数の分と客単価の分に分ける。2 つを足すと、差と一致する（docs/adr/0080-why-sales-changed.md）
func TestSplitChangeAddsUpToTheDifference(t *testing.T) {
	for _, c := range []struct {
		name             string
		now, before      analytics.Traffic
		customers, spend int64
		ok               bool
	}{
		{"客数だけが減った", analytics.Traffic{Sales: 2500, Customers: 10}, analytics.Traffic{Sales: 5000, Customers: 20}, -2500, 0, true},
		{"客単価だけが上がった", analytics.Traffic{Sales: 6000, Customers: 20}, analytics.Traffic{Sales: 5000, Customers: 20}, 0, 1000, true},
		{"割り切れない", analytics.Traffic{Sales: 128618601, Customers: 92577}, analytics.Traffic{Sales: 132994421, Customers: 95880}, -4581566, 205746, true},
		{"前の客数が無い", analytics.Traffic{Sales: 100, Customers: 1}, analytics.Traffic{Sales: 100}, 0, 0, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			customers, spend, ok := analytics.SplitChange(c.now, c.before)
			if customers != c.customers || spend != c.spend || ok != c.ok {
				t.Errorf("客数の分 %d・客単価の分 %d・%v。期待は %d・%d・%v", customers, spend, ok, c.customers, c.spend, c.ok)
			}
			if ok && customers+spend != c.now.Sales-c.before.Sales {
				t.Errorf("足すと %d。差は %d", customers+spend, c.now.Sales-c.before.Sales)
			}
		})
	}
}

// T-672: 日数の違いの分は、日数の差 × 比べる期間の、その種類の日の 1 日あたりの売上
func TestCalendarChange(t *testing.T) {
	weekend := analytics.DaySales{Kind: analytics.Weekend, Now: 9, Before: 10, SalesBefore: 4000}
	weekday := analytics.DaySales{Kind: analytics.Weekday, Now: 21, Before: 20, SalesBefore: 6000}
	got := analytics.CalendarChange([]analytics.DaySales{weekend, weekday})
	want := &analytics.DayChange{Effect: -100, Days: []analytics.DayCount{{Kind: analytics.Weekend, Now: 9, Before: 10}, {Kind: analytics.Weekday, Now: 21, Before: 20}}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("得た: %+v\n期待: %+v", got, want)
	}

	// 日数が同じ種類は並べない。全部同じなら出さない
	same := analytics.DaySales{Kind: analytics.Holiday, Now: 2, Before: 2, SalesBefore: 500}
	if got := analytics.CalendarChange([]analytics.DaySales{weekend, same, weekday}); !reflect.DeepEqual(got, want) {
		t.Errorf("同じ日数の祝日が入った: %+v", got)
	}
	if got := analytics.CalendarChange([]analytics.DaySales{same}); got != nil {
		t.Errorf("日数が同じなのに出た: %+v", got)
	}

	// 比べる期間に平日の祝日が無ければ、1 日あたりの売上が分からないので、平日として数える
	newHoliday := analytics.DaySales{Kind: analytics.Holiday, Now: 1}
	fewer := analytics.DaySales{Kind: analytics.Weekday, Now: 20, Before: 20, SalesBefore: 6000}
	got = analytics.CalendarChange([]analytics.DaySales{weekend, newHoliday, fewer})
	if !reflect.DeepEqual(got, want) {
		t.Errorf("祝日を平日として数えていない: %+v", got)
	}
	// 1 日あたりの売上が分からない種類が残れば、出さない
	if got := analytics.CalendarChange([]analytics.DaySales{{Kind: analytics.Weekend, Now: 1}}); got != nil {
		t.Errorf("分からないのに出た: %+v", got)
	}
}

// T-673: 差の大きい順（絶対値）に並べ、差のないものは出さない。割合は、全部が全体と同じ向きのときだけ
func TestLargestChangesAndTheirShare(t *testing.T) {
	part := func(id int, now, before int64) analytics.ChangePart {
		return analytics.ChangePart{ID: id, Name: "店", Now: now, Before: before}
	}
	parts := []analytics.ChangePart{part(1, 90, 100), part(2, 100, 100), part(3, 70, 100), part(4, 125, 100), part(5, 95, 100)}
	got := analytics.LargestChanges(parts, 3)
	if want := []analytics.ChangePart{part(3, 70, 100), part(4, 125, 100), part(1, 90, 100)}; !reflect.DeepEqual(got, want) {
		t.Errorf("得た: %+v\n期待: %+v", got, want)
	}
	if share := analytics.ShareOf(got, -20); share != nil {
		t.Errorf("逆向きのものがあるのに、割合 %v が出た", *share)
	}
	down := []analytics.ChangePart{part(3, 70, 100), part(1, 90, 100)}
	if share := analytics.ShareOf(down, -80); share == nil || *share != 0.5 {
		t.Errorf("割合が 0.5 でない: %v", share)
	}
	if share := analytics.ShareOf(down, -30); share != nil {
		t.Errorf("全体の差を超えるのに、割合 %v が出た", *share)
	}
}
