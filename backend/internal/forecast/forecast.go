// Package forecast は、先に作っておいた予測を DB から読む。予測を作るのは forecaster/（docs/adr/0012-forecasting.md）。
package forecast

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/domain/access"
)

// MaxHorizon は、何日先まで返せるか（openapi.yaml の horizon_days）。
const MaxHorizon = 28

const actualDays = 28 // 一緒に返す実績の日数

const metric = "rmsse"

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

// Reader は、予測を読む。
type Reader struct{ pool *pgxpool.Pool }

// NewReader は、pool の予測を読む。
func NewReader(pool *pgxpool.Pool) *Reader { return &Reader{pool: pool} }

// Get は、いちばん新しい予測を返す。
func (r *Reader) Get(ctx context.Context, query Query) (Forecast, error) {
	if query.HorizonDays < 1 || query.HorizonDays > MaxHorizon {
		return Forecast{}, fmt.Errorf("%w: 日数は 1〜%d です", ErrInvalidQuery, MaxHorizon)
	}
	// 店長は、店舗を省いても担当の店舗になる
	if store, limited := access.Limited(ctx); limited {
		if query.StoreID != nil && *query.StoreID != store.ID {
			return Forecast{}, access.ErrForbidden
		}
		query.StoreID = &store.ID
	}
	result := Forecast{Product: Named{ID: query.ProductID}}
	err := r.pool.QueryRow(ctx, "SELECT product_name FROM products WHERE product_id = $1", query.ProductID).
		Scan(&result.Product.Name)
	if err != nil {
		return Forecast{}, readError(err)
	}
	if query.StoreID != nil {
		store := Named{ID: *query.StoreID}
		if err := r.pool.QueryRow(ctx, "SELECT store_name FROM stores WHERE store_id = $1::int", store.ID).Scan(&store.Name); err != nil {
			return Forecast{}, readError(err)
		}
		result.Store = &store
	}

	var run int
	err = r.pool.QueryRow(ctx, `
		SELECT run_id, method, trained_until FROM forecast_runs r
		WHERE EXISTS (SELECT 1 FROM forecasts f WHERE f.run_id = r.run_id AND f.product_id = $1)
		ORDER BY trained_until DESC, run_id DESC LIMIT 1`, query.ProductID).
		Scan(&run, &result.Method, &result.TrainedUntil)
	if err != nil {
		return Forecast{}, readError(err)
	}

	rows, err := r.pool.Query(ctx, `
		SELECT day::date, coalesce(sum(s.units), 0)::int
		FROM generate_series($1::date - ($2::int - 1), $1::date, interval '1 day') AS day
		LEFT JOIN v_sales s ON s.day_date = day::date AND s.product_id = $3 AND ($4::int IS NULL OR s.store_id = $4)
		GROUP BY day ORDER BY day`, result.TrainedUntil, actualDays, query.ProductID, query.StoreID)
	if err != nil {
		return Forecast{}, readError(err)
	}
	if result.Actuals, err = pgx.CollectRows(rows, pgx.RowToStructByPos[DailyUnits]); err != nil {
		return Forecast{}, readError(err)
	}

	rows, err = r.pool.Query(ctx, `
		SELECT target_date, sum(predicted_units)::float8 FROM forecasts
		WHERE run_id = $1 AND product_id = $2 AND ($3::int IS NULL OR store_id = $3)
		  AND target_date <= $4::date + $5::int
		GROUP BY target_date ORDER BY target_date`,
		run, query.ProductID, query.StoreID, result.TrainedUntil, query.HorizonDays)
	if err != nil {
		return Forecast{}, readError(err)
	}
	if result.Predictions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[DailyPrediction]); err != nil {
		return Forecast{}, readError(err)
	}

	accuracy := hidden(result.TrainedUntil)
	err = r.pool.QueryRow(ctx, `
		SELECT score::float8, baseline_score::float8 FROM v_forecast_accuracy
		WHERE run_id = $1 AND product_id = $2 AND metric = $3`, run, query.ProductID, metric).
		Scan(&accuracy.Score, &accuracy.BaselineScore)
	switch {
	case err == nil:
		result.Accuracy = &accuracy
	case !errors.Is(err, pgx.ErrNoRows):
		return Forecast{}, readError(err)
	}
	return result, nil
}

// Summary は、いちばん新しい予測の、全商品の当たり具合を返す。
func (r *Reader) Summary(ctx context.Context) (Summary, error) {
	var summary Summary
	var trainedUntil time.Time
	err := r.pool.QueryRow(ctx, `
		SELECT method, trained_until, avg(score)::float8, avg(baseline_score)::float8,
		       count(*)::int, (count(*) FILTER (WHERE score < baseline_score))::int
		FROM v_forecast_accuracy
		WHERE metric = $1 AND run_id = (SELECT run_id FROM forecast_runs ORDER BY trained_until DESC, run_id DESC LIMIT 1)
		GROUP BY method, trained_until`, metric).
		Scan(&summary.Method, &trainedUntil, &summary.Accuracy.Score, &summary.Accuracy.BaselineScore,
			&summary.Products, &summary.Better)
	if err != nil {
		return Summary{}, readError(err)
	}
	period := hidden(trainedUntil)
	summary.Accuracy.From, summary.Accuracy.To = period.From, period.To
	return summary, nil
}

// hidden は、当たり具合を測るために隠した 28 日。
func hidden(trainedUntil time.Time) Accuracy {
	return Accuracy{From: trainedUntil.AddDate(0, 0, 1-MaxHorizon), To: trainedUntil}
}

func readError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return fmt.Errorf("予測を読めません: %w", err)
}
