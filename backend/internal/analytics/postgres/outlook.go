package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

// Outlook は、データの最後の日の在庫と、その先の予測から、次の入庫までに在庫が切れそうな店舗 × 商品を、足りない数の多い順に返す
// （docs/adr/0052-stock-outlook.md）。store を指定すると、その店舗だけ。店長は、担当の店舗だけ（ほかの店舗の指定は access.ErrForbidden）。
// 最新の予測を作った日が、在庫の最後の日と違うとき、予測か在庫がないときは analytics.ErrNoOutlook。
func (s *Sales) Outlook(ctx context.Context, store *int) (analytics.OutlookReport, error) {
	store, asOf, runID, err := s.outlookBasis(ctx, store)
	if err != nil {
		return analytics.OutlookReport{}, err
	}

	// 次の入庫の日は、店舗 × カテゴリの入庫の曜日のうち、最後の日の翌日から数えて最初のもの。予測は、その前の日まで
	rows, err := s.pool.Query(ctx, `
		WITH next_delivery AS (
		  SELECT ds.store_id, ds.category_id, min(g.n)::int AS gap
		  FROM delivery_schedules ds, generate_series(1, 7) AS g(n)
		  WHERE extract(isodow FROM $2::date + g.n)::int = ds.day_of_week
		  GROUP BY ds.store_id, ds.category_id)
		SELECT i.store_id::int, st.store_name, i.product_id, p.product_name, i.stock_end, nd.gap,
		       coalesce(array_agg(f.predicted_units::float8 ORDER BY f.target_date) FILTER (WHERE f.target_date IS NOT NULL), '{}')::float8[]
		FROM inventory_daily i
		JOIN products p ON p.product_id = i.product_id
		JOIN stores st ON st.store_id = i.store_id
		JOIN next_delivery nd ON nd.store_id = i.store_id AND nd.category_id = p.category_id
		LEFT JOIN forecasts f ON f.run_id = $1 AND f.store_id = i.store_id AND f.product_id = i.product_id
		     AND f.target_date > $2::date AND f.target_date < $2::date + nd.gap
		WHERE i.day_date = $2::date AND ($3::int IS NULL OR i.store_id = $3)
		GROUP BY i.store_id, st.store_name, i.product_id, p.product_name, i.stock_end, nd.gap`, runID, asOf, store)
	if err != nil {
		return analytics.OutlookReport{}, fmt.Errorf("欠品の見込みを調べられません: %w", err)
	}
	defer rows.Close()

	report := analytics.OutlookReport{AsOf: asOf}
	var found []analytics.OutlookRow
	for rows.Next() {
		var row analytics.OutlookRow
		var gap int
		var daily []float64
		if err := rows.Scan(&row.StoreID, &row.StoreName, &row.ProductID, &row.ProductName, &row.Stock, &gap, &daily); err != nil {
			return analytics.OutlookReport{}, fmt.Errorf("欠品の見込みを読めません: %w", err)
		}
		projection := analytics.Project(row.Stock, daily)
		if projection.Shortage == 0 {
			continue
		}
		row.NextDelivery = asOf.AddDate(0, 0, gap)
		row.ExpectedUnits = projection.ExpectedUnits
		row.Shortage = projection.Shortage
		row.RunsOutOn = asOf.AddDate(0, 0, projection.RunsOutDay)
		found = append(found, row)
	}
	if err := rows.Err(); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return analytics.OutlookReport{}, fmt.Errorf("欠品の見込みを読めません: %w", err)
	}

	slices.SortFunc(found, func(a, b analytics.OutlookRow) int {
		switch {
		case a.Shortage != b.Shortage:
			return b.Shortage - a.Shortage
		case a.StoreID != b.StoreID:
			return a.StoreID - b.StoreID
		default:
			return a.ProductID - b.ProductID
		}
	})
	report.Total = len(found)
	report.Rows = found[:min(len(found), analytics.OutlookRows)]
	return report, nil
}

// outlookBasis は、欠品の見込みと発注点が、同じように決める土台を返す: 見る店舗（店長は担当の店舗だけ）、在庫の最後の日、最新の予測の回。
// 最新の予測を作った日が、在庫の最後の日と違うとき、予測か在庫がないときは analytics.ErrNoOutlook（古い予測と今の在庫を比べない）。
func (s *Sales) outlookBasis(ctx context.Context, store *int) (*int, time.Time, int, error) {
	if own := access.StoreID(ctx); own != nil {
		if store != nil && *store != *own {
			return nil, time.Time{}, 0, access.ErrForbidden
		}
		store = own
	}

	var asOf, trainedUntil *time.Time
	var runID *int
	err := s.pool.QueryRow(ctx, `SELECT (SELECT max(day_date) FROM inventory_daily),
			(SELECT trained_until FROM forecast_runs ORDER BY trained_until DESC, run_id DESC LIMIT 1),
			(SELECT run_id FROM forecast_runs ORDER BY trained_until DESC, run_id DESC LIMIT 1)`).Scan(&asOf, &trainedUntil, &runID)
	if err != nil {
		return nil, time.Time{}, 0, fmt.Errorf("在庫と予測の日を調べられません: %w", err)
	}
	if asOf == nil || trainedUntil == nil || runID == nil || !asOf.Equal(*trainedUntil) {
		return nil, time.Time{}, 0, analytics.ErrNoOutlook
	}
	return store, *asOf, *runID, nil
}
