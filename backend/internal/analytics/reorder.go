package analytics

import (
	"math"
	"time"
)

// 発注点（docs/adr/0053-reorder-point.md・docs/adr/0064-reorder-quantile.md・docs/adr/0066-order-lead-time.md）。在庫・予測・入庫の予定に、
// 日ごとの 95% 点・入荷までの日数・発注済みの数を足して比べる。見る期間は、次に発注できる入庫の前の日まで。

const (
	// ReorderRows は、発注点で返す行の最大。
	ReorderRows = 20
	// TopRows は、最初の画面に名指しで出す行の最大（docs/adr/0082-home-priority-items.md）。
	TopRows = 3
	// HistoryDays は、行のグラフに出す、過去の在庫の日数（最後の日を含む）。
	HistoryDays = 14
)

// ReorderRow は、在庫が発注点以下の、店舗 × 商品の 1 組。
type ReorderRow struct {
	StoreID      int
	StoreName    string
	ProductID    int
	ProductName  string
	Stock        int       // 今の在庫（予測を作った日の終わり）
	OnOrder      int       // 発注済みの数（まだ届いていない発注のうち、次に発注できる入庫より前に届く数の合計）
	ReorderPoint float64   // 発注点（小数 1 桁）
	Shortfall    int       // 不足の目安（発注点 − 今の在庫 − 発注済みの数。切り上げ）
	NextDelivery time.Time // 次の入庫の日
	// 次に発注できる入庫の日（最後の日 ＋ 入荷までの日数 より後の、最初の入庫の日）。見る期間は、この前の日まで
	NextOrderableDelivery time.Time
	StockoutExpected      bool      // 欠品の見込みか（届く数を足しながら予測を引いて、足りない日がある）
	LostSales             int       // 機会ロスの見込み（円）。次に発注できる入庫の前の日までに足りない数 × 基準価格
	History               []int     // 直近 HistoryDays 日の終わりの在庫（古い順。最後が Stock）。グラフ用
	Forecast              []float64 // 最後の日の翌日から、次に発注できる入庫の前の日までの、日ごとの予測。グラフ用
	Arrivals              []int     // Forecast と同じ日の並びの、その日の朝に届く発注済みの数。グラフ用
	ReorderPoints         []float64 // 最後の日から、次に発注できる入庫の前の日までの、日ごとの発注点（DailyReorderPoints）。グラフ用
	StockoutRisk          float64   // 欠品リスク（次に発注できる入庫の前の日までに在庫が 0 になる確率。StockState。欠品中は 1）
	RiskTier              RiskLevel // 欠品リスクの段階。欠品中は RiskOut
	RiskFrom              time.Time // 欠品リスクが出る日（確率が初めて 5% 以上になる日）。無い組と欠品中はゼロの日付
}

// ReorderReport は、発注点以下の商品の一覧。
type ReorderReport struct {
	AsOf         time.Time // 今の在庫の日（予測を作った日。ふだんは、データの最後の日）
	StockThrough time.Time // 在庫のデータの最後の日。AsOf より新しければ、その日までの予測がまだできていない（docs/adr/0089-forecast-after-batch.md）
	Total        int       // 発注点以下の組の全部の数
	OutOfStock   int       // そのうち、今の在庫が 0 の組の数（欠品中）
	HighRisk     int       // そのうち、今の在庫が 1 以上で、欠品リスクが高・中・低の組の数（docs/adr/0069-stockout-terms.md。欠品中とは重ならない）
	MediumRisk   int
	LowRisk      int
	Rows         []ReorderRow
	// 最初の画面用。Rows と同じ並びの、上から TopRows 件まで。Rows を切る前の全部から選ぶ
	TopRisk []StockoutItem // 欠品リスクが高の組。発注の期限が付く
	TopOut  []ReorderRow   // 欠品中の組
}

// CompareReorder は、発注点の行の並び（slices.SortFunc 用）。機会ロスの見込みの大きい順。同じなら不足の目安の多い順、それも同じなら店舗・商品の番号の順。
func CompareReorder(a, b ReorderRow) int {
	switch {
	case a.LostSales != b.LostSales:
		return b.LostSales - a.LostSales
	case a.Shortfall != b.Shortfall:
		return b.Shortfall - a.Shortfall
	case a.StoreID != b.StoreID:
		return a.StoreID - b.StoreID
	default:
		return a.ProductID - b.ProductID
	}
}

// Reordering は、在庫と、次に発注できる入庫の前の日までの予測・95% 点から見た、発注点との比べ。
type Reordering struct {
	ReorderPoint     float64 // 発注点（小数 1 桁）
	Shortfall        int     // 不足の目安（丸める前の値の切り上げ）。下回りでなければ 0
	Below            bool    // 在庫が発注点以下か（丸める前の値で比べる）
	StockoutExpected bool    // 欠品の見込みか
}

// Reorder は、在庫 stock と、次に発注できる入庫の前の日までの、日ごとの届く数 arrivals・予測 daily・95% 点 upper（同じ日の並び）から、
// 発注点と比べを返す。発注点は二乗和（RootSumSquare）。今の在庫 ＋ 発注済みの数（arrivals の合計）が発注点以下なら下回り。
// 欠品の見込みは、届く数を足しながら予測を引いて見る（ProjectArrivals）。
func Reorder(stock int, arrivals []int, daily, upper []float64) Reordering {
	point := RootSumSquare(daily, upper)
	have := stock
	for _, units := range arrivals {
		have += units
	}
	result := Reordering{ReorderPoint: math.Round(point*10) / 10, StockoutExpected: ProjectArrivals(stock, arrivals, daily).Shortage > 0}
	if float64(have) <= point {
		result.Below = true
		result.Shortfall = int(math.Ceil(point - float64(have)))
	}
	return result
}

// RootSumSquare は、発注点の「二乗和」: 予測 daily の合計 ＋ √（日ごとの余裕〔95% 点 upper − 予測。負なら 0〕の二乗の合計）。丸めない。
// 日ごとのぶれが独立なら、合計のぶれは二乗和の平方根になる（docs/adr/0066-order-lead-time.md。研究では少なめに出るとされる）。
func RootSumSquare(daily, upper []float64) float64 {
	sum, squares := 0.0, 0.0
	for i, units := range daily {
		sum += units
		if i < len(upper) {
			if margin := upper[i] - units; margin > 0 {
				squares += margin * margin
			}
		}
	}
	return sum + math.Sqrt(squares)
}
