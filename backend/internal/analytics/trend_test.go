package analytics_test

import (
	"slices"
	"testing"

	"storechat/internal/analytics"
)

// T-469: 日ごとの発注点は、今日から次の入庫の前の日までの（95% 点の日数 ＋ 1）個。i 番目は、i ＋ 1 日目から次の入庫の前の日までの
// 95% 点の合計（小数 1 桁）で、最初が今日の発注点、最後は 0（docs/adr/0065-stock-trend.md）
func TestDailyReorderPoints(t *testing.T) {
	cases := []struct {
		name  string
		upper []float64
		want  []float64
	}{
		{"次の入庫が翌日（足す日がない）", nil, []float64{0}},
		{"1 日", []float64{3}, []float64{3, 0}},
		{"2 日（小数 1 桁に丸める）", []float64{3, 2.26}, []float64{5.3, 2.3, 0}},
		{"3 日", []float64{1.5, 2, 4}, []float64{7.5, 6, 4, 0}},
	}
	for _, c := range cases {
		if got := analytics.DailyReorderPoints(c.upper); !slices.Equal(got, c.want) {
			t.Errorf("%s: 得た %v、期待 %v", c.name, got, c.want)
		}
	}
}
