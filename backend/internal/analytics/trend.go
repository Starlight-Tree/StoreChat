package analytics

import (
	"errors"
	"math"
	"time"
)

// 在庫の推移のページ（docs/adr/0065-stock-trend.md）。店舗 × 商品の 1 組の、過去の在庫と、次の入庫までの予測・日ごとの発注点。

// TrendDays は、在庫の推移のページに出す、過去の在庫の日数（最後の日を含む）。
const TrendDays = 28

// ErrNoItem は、店舗 × 商品の組が、データの最後の日の在庫にないことを表す。
var ErrNoItem = errors.New("その店舗と商品の在庫はありません")

// StockDay は、在庫の推移の 1 日。
type StockDay struct {
	Day      time.Time
	Stock    int // その日の終わりの在庫
	Received int // その日の入庫の数
}

// StockTrend は、店舗 × 商品の 1 組の在庫の推移。今日の数（発注点・状態・失う売上）は、発注点の一覧（ReorderPoints）と同じ計算。
type StockTrend struct {
	AsOf             time.Time
	StoreID          int
	StoreName        string
	ProductID        int
	ProductName      string
	Stock            int       // 今の在庫（データの最後の日の終わり）
	NextDelivery     time.Time // 次の入庫の日
	ReorderPoint     float64   // 今日の発注点（小数 1 桁）。次の入庫が翌日なら 0
	Below            bool      // 発注点以下か。次の入庫が翌日の組は、一覧と同じく、発注点以下にしない
	Shortfall        int       // 不足の目安（発注点以下でなければ 0）
	StockoutExpected bool      // 欠品の見込みか
	LostSales        int       // 欠品で失う売上の見込み（円）
	History          []StockDay
	Forecast         []float64 // 最後の日の翌日から、次の入庫の前の日までの、日ごとの予測
	ReorderPoints    []float64 // 最後の日（今日）から、次の入庫の前の日までの、日ごとの発注点（DailyReorderPoints）
}

// DailyReorderPoints は、日ごとの発注点を返す。i 番目は、最後の日から i 日後の発注点で、その翌日から次の入庫の前の日までの
// 95% 点 upper の合計（小数 1 桁）。並びは、最後の日（今日）から次の入庫の前の日までの len(upper)+1 個。最初は今日の発注点、最後は 0。
func DailyReorderPoints(upper []float64) []float64 {
	points := make([]float64, len(upper)+1)
	left := 0.0
	for i := len(upper) - 1; i >= 0; i-- {
		left += upper[i]
		points[i] = math.Round(left*10) / 10
	}
	return points
}
