package analytics

import (
	"math"
	"time"
)

// 発注点（docs/adr/0053-reorder-point.md）。在庫が切れる見込み（outlook.go）と同じ在庫・予測・入庫の予定から、安全在庫まで含めた余裕を比べる。

const (
	// ReorderRows は、発注点で返す行の最大。
	ReorderRows = 20
	// ServiceFactor は、安全在庫の係数（サービス水準 95%）。
	ServiceFactor = 1.65
	// SpreadDays は、販売数のばらつきを見る直近の日数。販売のない日（行のない日）も 0 個として数える。
	SpreadDays = 56
	// HistoryDays は、行のグラフに出す、過去の在庫の日数（最後の日を含む）。
	HistoryDays = 14
)

// ReorderRow は、在庫が発注点以下の、店舗 × 商品の 1 組。
type ReorderRow struct {
	StoreID          int
	StoreName        string
	ProductID        int
	ProductName      string
	Stock            int       // 今の在庫（データの最後の日の終わり）
	ReorderPoint     float64   // 発注点（小数 1 桁）
	Shortfall        int       // 不足の目安（発注点 − 今の在庫。切り上げ）
	NextDelivery     time.Time // 次の入庫の日
	StockoutExpected bool      // 欠品の見込みか（売れる見込みが今の在庫より多い）
	LostSales        int       // 欠品で失う売上の見込み（円）。次の入庫の前の日までに足りない数 × 基準価格
	History          []int     // 直近 HistoryDays 日の終わりの在庫（古い順。最後が Stock）。グラフ用
	Forecast         []float64 // 最後の日の翌日から、次の入庫の前の日までの、日ごとの予測。グラフ用
}

// ReorderReport は、発注点以下の商品の一覧。
type ReorderReport struct {
	AsOf       time.Time // 今の在庫の日（データの最後の日）
	Total      int       // 発注点以下の組の全部の数
	OutOfStock int       // そのうち、今の在庫が 0 の組の数（欠品中）
	RunsOut    int       // そのうち、今の在庫が 0 でなく、欠品の見込みの組の数（入庫までに切れる）
	Rows       []ReorderRow
}

// CompareReorder は、発注点の行の並び（slices.SortFunc 用）。失う売上の見込みの多い順。同じなら不足の目安の多い順、それも同じなら店舗・商品の番号の順。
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

// Reordering は、在庫と、次の入庫の前の日までの予測、直近の販売数から見た、発注点との比べ。
type Reordering struct {
	ReorderPoint     float64 // 発注点（小数 1 桁）
	Shortfall        int     // 不足の目安（丸める前の値の切り上げ）。下回りでなければ 0
	Below            bool    // 在庫が発注点以下か（丸める前の値で比べる）
	StockoutExpected bool    // 欠品の見込みか
}

// Reorder は、在庫 stock と、次の入庫の前の日までの 1 日ごとの予測 daily から、発注点と比べを返す。
// sum と sumSquares は、直近 SpreadDays 日の販売数の合計と 2 乗の合計（行のある日だけ。ない日は 0 個）。安全在庫は、1.65 × 標準偏差 × √（daily の日数）。
func Reorder(stock int, daily []float64, sum, sumSquares float64) Reordering {
	expected := 0.0
	for _, units := range daily {
		expected += units
	}
	variance := (sumSquares - sum*sum/SpreadDays) / (SpreadDays - 1)
	point := expected + ServiceFactor*math.Sqrt(math.Max(variance, 0))*math.Sqrt(float64(len(daily)))

	result := Reordering{ReorderPoint: math.Round(point*10) / 10, StockoutExpected: Project(stock, daily).Shortage > 0}
	if float64(stock) <= point {
		result.Below = true
		result.Shortfall = int(math.Ceil(point - float64(stock)))
	}
	return result
}
