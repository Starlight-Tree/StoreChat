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

// Outlook は、予測を作った日（ふだんは、データの最後の日）の在庫と、その先の予測から、次の入庫までに在庫が切れそうな店舗 × 商品を、足りない数の多い順に返す
// （docs/adr/0052-stock-outlook.md）。store を指定すると、その店舗だけ。店長は、担当の店舗だけ（ほかの店舗の指定は access.ErrForbidden）。
// 予測がないとき、予測を作った日の在庫がないときは analytics.ErrNoOutlook。
func (s *Sales) Outlook(ctx context.Context, store *int) (analytics.OutlookReport, error) {
	basis, err := s.outlookBasis(ctx, store)
	if err != nil {
		return analytics.OutlookReport{}, err
	}
	asOf := basis.asOf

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
		GROUP BY i.store_id, st.store_name, i.product_id, p.product_name, i.stock_end, nd.gap`, basis.runID, asOf, basis.store)
	if err != nil {
		return analytics.OutlookReport{}, fmt.Errorf("欠品の見込みを調べられません: %w", err)
	}
	defer rows.Close()

	report := analytics.OutlookReport{AsOf: asOf, StockThrough: basis.stockThrough}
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

// outlookBasis は、欠品の見込みと発注点が、同じように決める土台。
type outlookBasis struct {
	store        *int      // 見る店舗。nil なら全店舗（店長は、担当の店舗だけ）
	asOf         time.Time // 最新の予測を作った日。在庫も、この日のものを見る
	stockThrough time.Time // 在庫のデータの最後の日
	runID        int       // 最新の予測の回
}

// outlookBasis は、最新の予測の回と、その日の在庫を土台に決める。在庫がその日より新しくても、同じ日のものどうしで比べる
// （docs/adr/0089-forecast-after-batch.md）。予測がないとき、予測を作った日の在庫がないときは analytics.ErrNoOutlook。
func (s *Sales) outlookBasis(ctx context.Context, store *int) (outlookBasis, error) {
	if own := access.StoreID(ctx); own != nil {
		if store != nil && *store != *own {
			return outlookBasis{}, access.ErrForbidden
		}
		store = own
	}

	basis := outlookBasis{store: store}
	err := s.pool.QueryRow(ctx, `
		SELECT r.run_id, r.trained_until, i.last_day
		FROM (SELECT run_id, trained_until FROM forecast_runs ORDER BY trained_until DESC, run_id DESC LIMIT 1) r,
		     (SELECT max(day_date) AS last_day FROM inventory_daily) i
		WHERE EXISTS (SELECT 1 FROM inventory_daily WHERE day_date = r.trained_until)`).Scan(&basis.runID, &basis.asOf, &basis.stockThrough)
	if errors.Is(err, pgx.ErrNoRows) {
		return outlookBasis{}, analytics.ErrNoOutlook
	}
	if err != nil {
		return outlookBasis{}, fmt.Errorf("在庫と予測の日を調べられません: %w", err)
	}
	return basis, nil
}
