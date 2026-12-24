package analytics_test

import (
	"math"
	"testing"

	"storechat/internal/analytics"
)

// T-496: 欠品のリスクは、日ごとの需要を、平均＝予測・ばらつき＝（95% 点 − 予測）÷ 1.645 の正規分布とみなし、
// t 日目までの需要の合計が、t 日目までに使える数（今の在庫 ＋ その日の朝までに届く数）以上になる確率（使える数から 0.5 を引いて比べる）の、
// 窓の中の最大。おそれが出る日は、確率が初めて 5% 以上になる日（docs/adr/0067-stockout-risk.md）
func TestStockoutRisk(t *testing.T) {
	cases := []struct {
		name     string
		stock    int
		arrivals []int
		daily    []float64
		upper    []float64
		risk     float64
		from     int
	}{
		{
			// 1 日目は 1 − Φ(1.5) = 6.7%、2 日目は 1 − Φ(−1.5 ÷ √2) = 85.6%
			name: "届く数なし", stock: 5, arrivals: []int{0, 0}, daily: []float64{3, 3}, upper: []float64{3 + 1.645, 3 + 1.645},
			risk: 0.8555778, from: 1,
		},
		{
			// 1 日目は 1 − Φ(−1.5) = 93.3%。2 日目の朝に 10 個届くので、2 日目は 0% に近い。窓の中の最大を取る
			name: "届く数を、その日の朝に足す", stock: 2, arrivals: []int{0, 10}, daily: []float64{3, 3}, upper: []float64{3 + 1.645, 3 + 1.645},
			risk: 0.9331928, from: 1,
		},
		{
			name: "在庫が十分", stock: 40, arrivals: []int{0, 0}, daily: []float64{3, 3}, upper: []float64{3 + 1.645, 3 + 1.645},
			risk: 0, from: 0,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			risk, from := analytics.StockoutRisk(c.stock, c.arrivals, c.daily, c.upper)
			if math.Abs(risk-c.risk) > 1e-6 || from != c.from {
				t.Errorf("StockoutRisk = (%.7f, %d)、期待 (%.7f, %d)", risk, from, c.risk, c.from)
			}
		})
	}
}
