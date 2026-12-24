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

// T-497: 欠品のリスクの段階は、高（50% 以上）・中（20% 以上）・低（5% 以上）・なし。
// ばらつきが 0 の日だけの窓は、使える数 − 0.5 が予測の合計以下なら 100%、そうでなければ 0%（docs/adr/0067-stockout-risk.md）
func TestRiskTier(t *testing.T) {
	for _, c := range []struct {
		risk float64
		want analytics.RiskLevel
	}{
		{1, analytics.RiskHigh}, {0.5, analytics.RiskHigh}, {0.4999, analytics.RiskMedium}, {0.2, analytics.RiskMedium},
		{0.1999, analytics.RiskLow}, {0.05, analytics.RiskLow}, {0.0499, analytics.RiskNone}, {0, analytics.RiskNone},
	} {
		if got := analytics.RiskTier(c.risk); got != c.want {
			t.Errorf("RiskTier(%v) = %q、期待 %q", c.risk, got, c.want)
		}
	}

	// 95% 点が予測と同じ（ばらつき 0）: 1 日目は 5 − 0.5 − 3 = 1.5 > 0 で 0%、2 日目は 5 − 0.5 − 6 < 0 で 100%
	risk, from := analytics.StockoutRisk(5, []int{0, 0}, []float64{3, 3}, []float64{3, 3})
	if risk != 1 || from != 2 {
		t.Errorf("ばらつき 0: StockoutRisk = (%v, %d)、期待 (1, 2)", risk, from)
	}
	risk, from = analytics.StockoutRisk(7, []int{0, 0}, []float64{3, 3}, []float64{2, 2})
	if risk != 0 || from != 0 {
		t.Errorf("ばらつき 0（95%% 点が予測より小さい）: StockoutRisk = (%v, %d)、期待 (0, 0)", risk, from)
	}
}
