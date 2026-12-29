package analytics

import (
	"errors"
	"math"
	"time"
)

// 欠品の見込み（docs/adr/0052-stock-outlook.md）

// ErrNoOutlook は、欠品の見込みを出せないことを表す（在庫がない、予測がない、予測を作った日の在庫がない）。
var ErrNoOutlook = errors.New("欠品の見込みを出せません")

// OutlookRows は、欠品の見込みで返す行の最大。
const OutlookRows = 20

// OutlookRow は、次の入庫までに在庫が切れそうな、店舗 × 商品の 1 組。
type OutlookRow struct {
	StoreID       int
	StoreName     string
	ProductID     int
	ProductName   string
	Stock         int       // 今の在庫（データの最後の日の終わり）
	NextDelivery  time.Time // 次の入庫の日
	ExpectedUnits float64   // 次の入庫の前の日までに売れる見込み（小数 1 桁）
	Shortage      int       // 足りない数（切り上げ）
	RunsOutOn     time.Time // 在庫が 0 以下になる最初の日
}

// OutlookReport は、欠品の見込み。
type OutlookReport struct {
	AsOf         time.Time // 今の在庫の日（予測を作った日。ふだんは、データの最後の日）
	StockThrough time.Time // 在庫のデータの最後の日。AsOf より新しければ、その日までの予測がまだできていない（docs/adr/0089-forecast-after-batch.md）
	Total        int       // 切れそうな組の全部の数
	Rows         []OutlookRow
}

// Projection は、在庫と、次の入庫の前の日までの予測から見た、在庫の先行き。
type Projection struct {
	ExpectedUnits float64 // 売れる見込み（小数 1 桁）
	Shortage      int     // 足りない数（丸める前の値の切り上げ）。足りるなら 0
	RunsOutDay    int     // 在庫が 0 以下になる最初の日。最後の日の翌日が 1。ならなければ 0
}

// Project は、在庫 stock から、1 日ずつ予測 daily を引いて、先行きを返す。daily は、最後の日の翌日から、次の入庫の前の日まで。
func Project(stock int, daily []float64) Projection {
	return ProjectArrivals(stock, nil, daily)
}

// ProjectArrivals は、在庫 stock に、届く数 arrivals（daily と同じ日の並び。その日の朝に届く）を足しながら、1 日ずつ予測 daily を引いて、
// 先行きを返す。足りない日の不足は、あとで届いても戻らない（docs/adr/0066-order-lead-time.md）。届く数がなければ、
// 足りない数は「予測の合計 − 在庫」と同じ。
func ProjectArrivals(stock int, arrivals []int, daily []float64) Projection {
	var projection Projection
	sum, left, lost := 0.0, float64(stock), 0.0
	for i, units := range daily {
		if i < len(arrivals) {
			left += float64(arrivals[i])
		}
		sum += units
		left -= units
		if left <= 0 {
			if projection.RunsOutDay == 0 {
				projection.RunsOutDay = i + 1
			}
			lost -= left
			left = 0
		}
	}
	projection.ExpectedUnits = math.Round(sum*10) / 10
	if lost > 0 {
		projection.Shortage = int(math.Ceil(lost))
	}
	return projection
}
