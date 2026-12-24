package analytics

import (
	"math"
	"time"
)

// 発注点（docs/adr/0053-reorder-point.md・docs/adr/0064-reorder-quantile.md）。在庫が切れる見込み（outlook.go）と同じ在庫・予測・入庫の予定に、日ごとの 95% 点を足して比べる。

const (
	// ReorderRows は、発注点で返す行の最大。
	ReorderRows = 20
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
	ReorderPoints    []float64 // 最後の日から、次の入庫の前の日までの、日ごとの発注点（DailyReorderPoints）。グラフ用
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

// Reordering は、在庫と、次の入庫の前の日までの予測・95% 点から見た、発注点との比べ。
type Reordering struct {
	ReorderPoint     float64 // 発注点（小数 1 桁）
	Shortfall        int     // 不足の目安（丸める前の値の切り上げ）。下回りでなければ 0
	Below            bool    // 在庫が発注点以下か（丸める前の値で比べる）
	StockoutExpected bool    // 欠品の見込みか
}

// Reorder は、在庫 stock と、次の入庫の前の日までの 1 日ごとの予測 daily・95% 点 upper（同じ日の並び）から、発注点と比べを返す。
// 発注点は、upper の合計（95% 点は、予測のプログラムが、予測より小さくならないように入れている）。欠品の見込みは、daily で見る。
func Reorder(stock int, daily, upper []float64) Reordering {
	point := 0.0
	for _, units := range upper {
		point += units
	}

	result := Reordering{ReorderPoint: math.Round(point*10) / 10, StockoutExpected: Project(stock, daily).Shortage > 0}
	if float64(stock) <= point {
		result.Below = true
		result.Shortfall = int(math.Ceil(point - float64(stock)))
	}
	return result
}
