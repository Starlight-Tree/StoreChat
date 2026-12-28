// Package forecast は、予測の問いと結果の型、当たり具合を測る期間の規則。
// 予測を DB から読むのは、子の forecast/postgres。予測を作るのは forecaster/（docs/adr/0012-forecasting.md）。
package forecast

import (
	"errors"
	"fmt"
	"time"
)

// MaxHorizon は、何日先まで返せるか（openapi.yaml の horizon_days）。
const MaxHorizon = 28

// MethodEvent は、行事の時期だけ扱う商品の予測の手法（docs/adr/0079-event-order-deadline.md）。ほかの商品は、予測の回に残した手法。
const MethodEvent = "event_aligned"

var (
	// ErrInvalidQuery は、指定が仕様に合わないことを表す。
	ErrInvalidQuery = errors.New("予測の指定に誤りがあります")
	// ErrNotFound は、商品か店舗か、その予測がないことを表す。
	ErrNotFound = errors.New("予測がありません")
)

// Query は、どの予測を読むか。StoreID が nil なら、全店舗の合計。
type Query struct {
	ProductID   int
	StoreID     *int
	HorizonDays int
}

// Validate は、指定が仕様に合うかを確かめる。
func (q Query) Validate() error {
	if q.HorizonDays < 1 || q.HorizonDays > MaxHorizon {
		return fmt.Errorf("%w: 日数は 1〜%d です", ErrInvalidQuery, MaxHorizon)
	}
	return nil
}

// Named は、ID と名前。
type Named struct {
	ID   int
	Name string
}

// DailyUnits は、1 日の販売数。
type DailyUnits struct {
	Date  time.Time
	Units int
}

// DailyPrediction は、1 日の販売数の予測。
type DailyPrediction struct {
	Date  time.Time
	Units float64
}

// Accuracy は、当たり具合（RMSSE。小さいほど当たる）。From から To の 28 日を隠して予測し、比べたもの。
type Accuracy struct {
	Score, BaselineScore float64 // BaselineScore は、7 日前の値をそのまま使った場合
	From, To             time.Time
}

// Forecast は、1 つの商品の予測と、直近の実績。
type Forecast struct {
	Product      Named
	Store        *Named // 全店舗の合計なら nil
	Method       string
	TrainedUntil time.Time
	Actuals      []DailyUnits
	Predictions  []DailyPrediction
	Accuracy     *Accuracy // 全店舗の合計で測ったもの。測れていなければ nil
}

// Summary は、全部の商品の当たり具合。
type Summary struct {
	Method   string
	Accuracy Accuracy // 商品ごとの値の平均
	Products int      // 当たり具合を測った商品の数
	Better   int      // そのうち、基準より当たった数
}

// Hidden は、当たり具合を測るために隠した 28 日（点数は空）。
func Hidden(trainedUntil time.Time) Accuracy {
	return Accuracy{From: trainedUntil.AddDate(0, 0, 1-MaxHorizon), To: trainedUntil}
}
