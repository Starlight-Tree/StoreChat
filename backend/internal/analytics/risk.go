package analytics

import (
	"math"
	"time"
)

// 欠品のリスク（docs/adr/0067-stockout-risk.md）。発注点と同じ入力（在庫・日ごとの届く数・予測・95% 点）から、
// 次に発注できる入庫の前の日までに在庫が 0 になる確率を、乱数を使わずに出す。

// riskFrom は、「おそれが出る日」とみなす確率（5%。発注点の 95% と同じ基準）。
const riskFrom = 0.05

// spreadOf95 は、正規分布の 95% 点が、平均から何倍のばらつき離れているか。
const spreadOf95 = 1.645

// StockoutRisk は、在庫 stock と、同じ日の並びの届く数 arrivals・予測 daily・95% 点 upper から、
// 窓の中で在庫が 0 になる確率と、その確率が初めて 5% 以上になる日（1 始まりの何日後。無ければ 0）を返す。
// 日ごとの需要を、平均＝予測、ばらつき＝（95% 点 − 予測。負なら 0）÷ 1.645 の正規分布とみなし、
// t 日目までの需要の合計が、t 日目までに使える数（在庫 ＋ その日の朝までに届く数）以上になる確率
// （使える数から 0.5 を引いて比べる）を日ごとに出して、その最大を取る（どこかの日で 0 になる確率の下限）。
func StockoutRisk(stock int, arrivals []int, daily, upper []float64) (float64, int) {
	available := float64(stock)
	mean, variance := 0.0, 0.0
	risk, from := 0.0, 0
	for i, units := range daily {
		if i < len(arrivals) {
			available += float64(arrivals[i])
		}
		mean += units
		if i < len(upper) {
			if margin := upper[i] - units; margin > 0 {
				variance += (margin / spreadOf95) * (margin / spreadOf95)
			}
		}
		gap := available - 0.5 - mean
		var p float64
		switch {
		case variance > 0:
			p = 0.5 * math.Erfc(gap/math.Sqrt(variance)/math.Sqrt2)
		case gap <= 0:
			p = 1
		}
		risk = math.Max(risk, p)
		if from == 0 && risk >= riskFrom {
			from = i + 1
		}
	}
	return risk, from
}

// RiskLevel は、切れるおそれの段階。API の値と同じ文字。
type RiskLevel string

// 切れるおそれの段階（docs/adr/0067-stockout-risk.md）。在庫が 0 の組は、段階でなく欠品中（docs/adr/0069-stockout-terms.md）。
const (
	RiskOut    RiskLevel = "out"    // 今の在庫が 0（欠品中）。確率は 1、おそれが出る日はなし
	RiskHigh   RiskLevel = "high"   // 50% 以上
	RiskMedium RiskLevel = "medium" // 20% 以上
	RiskLow    RiskLevel = "low"    // 5% 以上
	RiskNone   RiskLevel = "none"   // 5% 未満（出さない）
)

// RiskDay は、最後の日 asOf と、StockoutRisk が返した何日後 from から、おそれが出る日。from が 0 ならゼロの日付。
func RiskDay(asOf time.Time, from int) time.Time {
	if from == 0 {
		return time.Time{}
	}
	return asOf.AddDate(0, 0, from)
}

// StockState は、在庫 stock と、StockoutRisk と同じ入力から、確率・段階・おそれが出る日（1 始まりの何日後。無ければ 0）を返す。
// 今の在庫が 0 の組は欠品中（RiskOut・確率 1・日なし）で、高・中・低には入れない（docs/adr/0069-stockout-terms.md）。
func StockState(stock int, arrivals []int, daily, upper []float64) (float64, RiskLevel, int) {
	if stock <= 0 {
		return 1, RiskOut, 0
	}
	risk, from := StockoutRisk(stock, arrivals, daily, upper)
	return risk, RiskTier(risk), from
}

// RiskTier は、切れるおそれ risk（0〜1）の段階。
func RiskTier(risk float64) RiskLevel {
	switch {
	case risk >= 0.5:
		return RiskHigh
	case risk >= 0.2:
		return RiskMedium
	case risk >= riskFrom:
		return RiskLow
	default:
		return RiskNone
	}
}
