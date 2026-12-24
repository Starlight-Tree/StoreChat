package analytics_test

import (
	"slices"
	"testing"

	"storechat/internal/analytics"
)

// T-469: 日ごとの発注点は、今日から次に発注できる入庫の前の日までの（予測の日数 ＋ 1）個。i 番目は、i ＋ 1 日目からその日までの
// 二乗和（予測の合計 ＋ √〔余裕の二乗の合計〕。小数 1 桁）で、最初が今日の発注点、最後は 0（docs/adr/0065-stock-trend.md・docs/adr/0066-order-lead-time.md）
func TestDailyReorderPoints(t *testing.T) {
	cases := []struct {
		name  string
		daily []float64
		upper []float64
		want  []float64
	}{
		{"足す日がない", nil, nil, []float64{0}},
		{"1 日（2 ＋ 1）", []float64{2}, []float64{3}, []float64{3, 0}},
		{"2 日（4 ＋ √2 ＝ 5.41、2 ＋ 1）", []float64{2, 2}, []float64{3, 3}, []float64{5.4, 3, 0}},
		{"95% 点が予測より小さい日は、余裕 0（1 ＋ 4 ＋ √(0 ＋ 3²) ＝ 8、4 ＋ 3）", []float64{1, 4}, []float64{0.5, 7}, []float64{8, 7, 0}},
	}
	for _, c := range cases {
		if got := analytics.DailyReorderPoints(c.daily, c.upper); !slices.Equal(got, c.want) {
			t.Errorf("%s: 得た %v、期待 %v", c.name, got, c.want)
		}
	}
}
