package analytics

import (
	"cmp"
	"errors"
	"math"
	"time"
)

// 在庫の推移のページ（docs/adr/0065-stock-trend.md）。店舗 × 商品の 1 組の、過去の在庫と、次に発注できる入庫の前の日までの予測・日ごとの発注点。

// TrendDays は、在庫の推移のページに出す、過去の在庫の日数（最後の日を含む）。
const TrendDays = 28

// ErrNoItem は、店舗 × 商品の組が、予測を作った日の在庫にないことを表す。
var ErrNoItem = errors.New("その店舗と商品の在庫はありません")

// StockDay は、在庫の推移の 1 日。
type StockDay struct {
	Day      time.Time
	Stock    int // その日の終わりの在庫
	Received int // その日の入庫の数
	Sold     int // その日に売れた数。売上の行が無い日は 0
}

// StockTrend は、店舗 × 商品の 1 組の在庫の推移。今日の数（発注点・状態・機会ロス）は、発注点の一覧（ReorderPoints）と同じ計算。
type StockTrend struct {
	AsOf         time.Time // 今の在庫の日（予測を作った日。ふだんは、データの最後の日）
	StockThrough time.Time // 在庫のデータの最後の日。AsOf より新しければ、その日までの予測がまだできていない（docs/adr/0089-forecast-after-batch.md）
	StoreID      int
	StoreName    string
	ProductID    int
	ProductName  string
	Stock        int       // 今の在庫（予測を作った日の終わり）
	OnOrder      int       // 発注済みの数（次に発注できる入庫より前に届く数の合計）
	NextDelivery time.Time // 次の入庫の日
	// 次に発注できる入庫の日（最後の日 ＋ 入荷までの日数 より後の、最初の入庫の日。docs/adr/0066-order-lead-time.md）
	NextOrderableDelivery time.Time
	ReorderPoint          float64 // 今日の発注点（小数 1 桁）
	Below                 bool    // 今の在庫 ＋ 発注済みの数 が発注点以下か
	Shortfall             int     // 不足の目安（発注点以下でなければ 0）
	StockoutExpected      bool    // 欠品の見込みか
	LostSales             int     // 機会ロスの見込み（円）
	History               []StockDay
	Forecast              []float64  // 最後の日の翌日から、次に発注できる入庫の前の日までの、日ごとの予測
	Arrivals              []int      // Forecast と同じ日の並びの、その日の朝に届く発注済みの数
	ReorderPoints         []float64  // 最後の日（今日）から、次に発注できる入庫の前の日までの、日ごとの発注点（DailyReorderPoints）
	StockoutRisk          float64    // 欠品リスク（発注点の一覧と同じ。docs/adr/0067-stockout-risk.md。欠品中は 1）
	RiskTier              RiskLevel  // 欠品リスクの段階。欠品中は RiskOut（docs/adr/0069-stockout-terms.md）
	RiskFrom              time.Time  // 欠品のおそれが出る日。無ければゼロの日付
	OrderDays             []OrderDay // 過去の発注の日（古い順）。その日までのデータで作った予測が残っている日だけ
}

// CompareTrends は、店舗ごとの在庫の推移の並び（slices.SortFunc 用。docs/adr/0092-stock-trend-stores.md）。
// 機会ロスの見込みの大きい順。同じなら欠品リスクの高い順、それも同じなら店舗の番号の順。
func CompareTrends(a, b StockTrend) int {
	return cmp.Or(cmp.Compare(b.LostSales, a.LostSales), cmp.Compare(b.StockoutRisk, a.StockoutRisk), cmp.Compare(a.StoreID, b.StoreID))
}

// OrderDay は、過去の発注の日の 1 つ（docs/adr/0091-past-order-points.md）。値は、その日に見えていた予測・在庫・発注から出す。
type OrderDay struct {
	Day              time.Time // 発注の日（入庫の日の、入荷までの日数だけ前の日）
	NextOrderDay     time.Time // 次の発注の日
	ReorderPoint     float64   // その日の、次に発注できる入庫の前の日までに要る数（小数 1 桁）。今日の発注点と同じ計算で、StockWithOnOrder と比べる
	ReorderLine      float64   // 在庫のグラフに描く発注点（小数 1 桁）。翌日の予測 ＋ SafetyStock で、店にある在庫と比べる
	SafetyStock      float64   // その日の安全在庫。ReorderPoint − 売れる見込み（小数 1 桁）
	StockWithOnOrder int       // その日の終わりの在庫 ＋ 発注済みの数（その日に出した発注も入る）
}

// OrderLevels は、日ごとの予測と 95% 点から、要る数（二乗和）・在庫のグラフに描く発注点（翌日の予測 ＋ 安全在庫）・安全在庫（要る数 − 予測の合計）を返す。
// どれも小数 1 桁。daily は 1 日以上。
func OrderLevels(daily, upper []float64) (reorderPoint, reorderLine, safetyStock float64) {
	expected := 0.0
	for _, units := range daily {
		expected += units
	}
	reorderPoint = math.Round(RootSumSquare(daily, upper)*10) / 10
	safetyStock = math.Max(0, math.Round((reorderPoint-expected)*10)/10)
	return reorderPoint, math.Round((daily[0]+safetyStock)*10) / 10, safetyStock
}

// DailyReorderPoints は、日ごとの発注点を返す。i 番目は、最後の日から i 日後の発注点で、その翌日から次に発注できる入庫の前の日までの
// 二乗和（RootSumSquare。小数 1 桁）。並びは、最後の日（今日）から次に発注できる入庫の前の日までの len(daily)+1 個。最初は今日の発注点、最後は 0。
func DailyReorderPoints(daily, upper []float64) []float64 {
	points := make([]float64, len(daily)+1)
	for i := range daily {
		points[i] = math.Round(RootSumSquare(daily[i:], upper[min(i, len(upper)):])*10) / 10
	}
	return points
}
