package analytics_test

import (
	"testing"

	"storechat/internal/analytics"
)

// T-402: 売れる見込みは小数 1 桁、足りない数は（丸める前の値で）切り上げ。切れる日は、予測を 1 日ずつ引いて、在庫が 0 以下になる最初の日（docs/adr/0052-stock-outlook.md）
func TestProjectStock(t *testing.T) {
	cases := []struct {
		name  string
		stock int
		daily []float64
		want  analytics.Projection
	}{
		{"3 日目に切れる", 3, []float64{1.26, 1.26, 1.26}, analytics.Projection{ExpectedUnits: 3.8, Shortage: 1, RunsOutDay: 3}},
		{"丸めると足りて見えても、足りない数は丸める前で切り上げる", 3, []float64{1.01, 1.01, 1.01}, analytics.Projection{ExpectedUnits: 3.0, Shortage: 1, RunsOutDay: 3}},
		{"ちょうど 0 になる日は、切れる日", 4, []float64{2, 2}, analytics.Projection{ExpectedUnits: 4, Shortage: 0, RunsOutDay: 2}},
		{"足りる", 10, []float64{2, 2, 2}, analytics.Projection{ExpectedUnits: 6, Shortage: 0, RunsOutDay: 0}},
		{"在庫が 0 なら、1 日目に切れる", 0, []float64{3, 3}, analytics.Projection{ExpectedUnits: 6, Shortage: 6, RunsOutDay: 1}},
		{"予測が空（次の入庫が翌日）", 5, nil, analytics.Projection{}},
	}
	for _, c := range cases {
		if got := analytics.Project(c.stock, c.daily); got != c.want {
			t.Errorf("%s: 得た %+v、期待 %+v", c.name, got, c.want)
		}
	}
}

// T-492: 届く数を入荷の日の朝に足しながら、予測を 1 日ずつ引く。届く前に切れて足りなかった数は、届いても戻らない（docs/adr/0066-order-lead-time.md）
func TestProjectArrivals(t *testing.T) {
	cases := []struct {
		name     string
		stock    int
		arrivals []int
		daily    []float64
		want     analytics.Projection
	}{
		{"届く数がなければ、Project と同じ", 3, nil, []float64{1.26, 1.26, 1.26}, analytics.Projection{ExpectedUnits: 3.8, Shortage: 1, RunsOutDay: 3}},
		{"1 日目に切れて 1 個足りない。2 日目に 3 個届いても、1 日目の分は戻らない", 1, []int{0, 3}, []float64{2, 2},
			analytics.Projection{ExpectedUnits: 4, Shortage: 1, RunsOutDay: 1}},
		{"在庫 0 でも、1 日目の朝に届けば足りる", 0, []int{5}, []float64{2, 2}, analytics.Projection{ExpectedUnits: 4, Shortage: 0, RunsOutDay: 0}},
		{"届いたあとに、また切れる（3 日目に 1.5 個足りない → 切り上げて 2）", 1, []int{3}, []float64{2, 1, 2.5},
			analytics.Projection{ExpectedUnits: 5.5, Shortage: 2, RunsOutDay: 3}},
	}
	for _, c := range cases {
		if got := analytics.ProjectArrivals(c.stock, c.arrivals, c.daily); got != c.want {
			t.Errorf("%s:\n得た %+v\n期待 %+v", c.name, got, c.want)
		}
	}
}
