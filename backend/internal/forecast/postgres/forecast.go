// Package postgres は、先に作っておいた予測を PostgreSQL から読む。型と規則は、親の forecast にある。予測を作るのは forecaster/（docs/adr/0012-forecasting.md）。
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/access"
	"storechat/internal/forecast"
)

const actualDays = 28 // 一緒に返す実績の日数

const metric = "rmsse"

// Reader は、予測を読む。
type Reader struct{ pool *pgxpool.Pool }

// NewReader は、pool の予測を読む。
func NewReader(pool *pgxpool.Pool) *Reader { return &Reader{pool: pool} }

// Get は、いちばん新しい予測を返す。
func (r *Reader) Get(ctx context.Context, query forecast.Query) (forecast.Forecast, error) {
	if err := query.Validate(); err != nil {
		return forecast.Forecast{}, err
	}
	// 店長は、店舗を省いても担当の店舗になる
	if store, limited := access.Limited(ctx); limited {
		if query.StoreID != nil && *query.StoreID != store.ID {
			return forecast.Forecast{}, access.ErrForbidden
		}
		query.StoreID = &store.ID
	}
	result := forecast.Forecast{Product: forecast.Named{ID: query.ProductID}}
	var event bool // 行事の時期だけ扱う商品か
	err := r.pool.QueryRow(ctx, `
		SELECT product_name, EXISTS (SELECT 1 FROM event_products e WHERE e.product_id = p.product_id)
		FROM products p WHERE product_id = $1`, query.ProductID).Scan(&result.Product.Name, &event)
	if err != nil {
		return forecast.Forecast{}, readError(err)
	}
	if query.StoreID != nil {
		store := forecast.Named{ID: *query.StoreID}
		if err := r.pool.QueryRow(ctx, "SELECT store_name FROM stores WHERE store_id = $1::int", store.ID).Scan(&store.Name); err != nil {
			return forecast.Forecast{}, readError(err)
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
		return forecast.Forecast{}, readError(err)
	}
	if event {
		result.Method = forecast.MethodEvent
	}

	rows, err := r.pool.Query(ctx, `
		SELECT day::date, coalesce(sum(s.units), 0)::int
		FROM generate_series($1::date - ($2::int - 1), $1::date, interval '1 day') AS day
		LEFT JOIN v_sales s ON s.day_date = day::date AND s.product_id = $3 AND ($4::int IS NULL OR s.store_id = $4)
		GROUP BY day ORDER BY day`, result.TrainedUntil, actualDays, query.ProductID, query.StoreID)
	if err != nil {
		return forecast.Forecast{}, readError(err)
	}
	if result.Actuals, err = pgx.CollectRows(rows, pgx.RowToStructByPos[forecast.DailyUnits]); err != nil {
		return forecast.Forecast{}, readError(err)
	}

	rows, err = r.pool.Query(ctx, `
		SELECT target_date, sum(predicted_units)::float8 FROM forecasts
		WHERE run_id = $1 AND product_id = $2 AND ($3::int IS NULL OR store_id = $3)
		  AND target_date <= $4::date + $5::int
		GROUP BY target_date ORDER BY target_date`,
		run, query.ProductID, query.StoreID, result.TrainedUntil, query.HorizonDays)
	if err != nil {
		return forecast.Forecast{}, readError(err)
	}
	if result.Predictions, err = pgx.CollectRows(rows, pgx.RowToStructByPos[forecast.DailyPrediction]); err != nil {
		return forecast.Forecast{}, readError(err)
	}

	accuracy := forecast.Hidden(result.TrainedUntil)
	err = r.pool.QueryRow(ctx, `
		SELECT score::float8, baseline_score::float8 FROM v_forecast_accuracy
		WHERE run_id = $1 AND product_id = $2 AND metric = $3`, run, query.ProductID, metric).
		Scan(&accuracy.Score, &accuracy.BaselineScore)
	switch {
	case err == nil:
		result.Accuracy = &accuracy
	case !errors.Is(err, pgx.ErrNoRows):
		return forecast.Forecast{}, readError(err)
	}
	return result, nil
}

// Summary は、いちばん新しい予測の、全商品の当たり具合を返す。
func (r *Reader) Summary(ctx context.Context) (forecast.Summary, error) {
	var summary forecast.Summary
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
		return forecast.Summary{}, readError(err)
	}
	period := forecast.Hidden(trainedUntil)
	summary.Accuracy.From, summary.Accuracy.To = period.From, period.To
	return summary, nil
}

func readError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return forecast.ErrNotFound
	}
	return fmt.Errorf("予測を読めません: %w", err)
}
