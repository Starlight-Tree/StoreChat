package analytics

import (
	"errors"
	"math"
	"time"
)

// 欠品の見込み（docs/adr/0052-stock-outlook.md）

// ErrNoOutlook は、欠品の見込みを出せないことを表す（在庫がない、予測がない、予測を作った日が在庫の最後の日と違う）。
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
	AsOf  time.Time // 今の在庫の日（データの最後の日）
	Total int       // 切れそうな組の全部の数
	Rows  []OutlookRow
}

// Projection は、在庫と、次の入庫の前の日までの予測から見た、在庫の先行き。
type Projection struct {
	ExpectedUnits float64 // 売れる見込み（小数 1 桁）
	Shortage      int     // 足りない数（丸める前の値の切り上げ）。足りるなら 0
	RunsOutDay    int     // 在庫が 0 以下になる最初の日。最後の日の翌日が 1。ならなければ 0
}

// Project は、在庫 stock から、1 日ずつ予測 daily を引いて、先行きを返す。daily は、最後の日の翌日から、次の入庫の前の日まで。
func Project(stock int, daily []float64) Projection {
	var projection Projection
	sum, left := 0.0, float64(stock)
	for i, units := range daily {
		sum += units
		left -= units
		if projection.RunsOutDay == 0 && left <= 0 {
			projection.RunsOutDay = i + 1
		}
	}
	projection.ExpectedUnits = math.Round(sum*10) / 10
	if short := sum - float64(stock); short > 0 {
		projection.Shortage = int(math.Ceil(short))
	}
	return projection
}
