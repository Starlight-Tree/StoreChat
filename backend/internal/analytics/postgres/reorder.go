package postgres

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"storechat/internal/analytics"
)

// reorderSQL は、発注点の一覧と在庫の推移が読む、店舗 × 商品ごとの在庫・入庫の日・予測・届く数（docs/adr/0066-order-lead-time.md）。
// where は、在庫の行の絞り込み（このファイルの固定の文字だけ。$1 は予測の回、$2 は予測を作った日＝下の「最後の日」）。
// 発注は、その日までに出したものだけを数える（在庫のデータが先に進んでいても、その日の時点の数にする）。
// 次の入庫は、最後の日の翌日から数えた最初の入庫の曜日まで。次に発注できる入庫は、最後の日 ＋ 入荷までの日数（無ければ 1 日）より後の、最初の入庫まで。
// 予測と 95% 点と届く数は、最後の日の翌日から、次に発注できる入庫の前の日まで。
func reorderSQL(where string) string {
	return `
		WITH reach AS (
		  SELECT ds.store_id, p.product_id, min(g.n)::int AS next_gap,
		         coalesce(min(g.n) FILTER (WHERE g.n > coalesce(lt.lead_days, 1)), 14)::int AS orderable_gap
		  FROM delivery_schedules ds
		  JOIN products p ON p.category_id = ds.category_id
		  LEFT JOIN lead_times lt ON lt.product_id = p.product_id
		  CROSS JOIN generate_series(1, 14) AS g(n)
		  WHERE extract(isodow FROM $2::date + g.n)::int = ds.day_of_week
		  GROUP BY ds.store_id, p.product_id)
		SELECT i.store_id::int, st.store_name, i.product_id, p.product_name, p.base_price, i.stock_end, r.next_gap, r.orderable_gap,
		       coalesce(array_agg(f.predicted_units::float8 ORDER BY f.target_date) FILTER (WHERE f.target_date IS NOT NULL), '{}')::float8[],
		       coalesce(array_agg(f.upper_units::float8 ORDER BY f.target_date) FILTER (WHERE f.upper_units IS NOT NULL), '{}')::float8[],
		       coalesce(bool_or(f.target_date IS NOT NULL AND f.upper_units IS NULL), false),
		       (SELECT coalesce(array_agg(po.arrives_on - $2::date ORDER BY po.arrives_on), '{}')::int[] FROM purchase_orders po
		        WHERE po.store_id = i.store_id AND po.product_id = i.product_id
		          AND po.day_date <= $2::date AND po.arrives_on > $2::date AND po.arrives_on < $2::date + r.orderable_gap),
		       (SELECT coalesce(array_agg(po.units ORDER BY po.arrives_on), '{}')::int[] FROM purchase_orders po
		        WHERE po.store_id = i.store_id AND po.product_id = i.product_id
		          AND po.day_date <= $2::date AND po.arrives_on > $2::date AND po.arrives_on < $2::date + r.orderable_gap)
		FROM inventory_daily i
		JOIN products p ON p.product_id = i.product_id
		JOIN stores st ON st.store_id = i.store_id
		JOIN reach r ON r.store_id = i.store_id AND r.product_id = i.product_id
		LEFT JOIN forecasts f ON f.run_id = $1 AND f.store_id = i.store_id AND f.product_id = i.product_id
		     AND f.target_date > $2::date AND f.target_date < $2::date + r.orderable_gap
		WHERE i.day_date = $2::date AND ` + where + `
		GROUP BY i.store_id, st.store_name, i.product_id, p.product_name, p.base_price, i.stock_end, r.next_gap, r.orderable_gap`
}

// reorderBasis は、reorderSQL の 1 行。
type reorderBasis struct {
	storeID, productID       int
	storeName, productName   string
	price, stock             int
	nextGap, orderableGap    int
	daily, upper             []float64
	noUpper                  bool
	arrivalDays, arrivalUnit []int
}

func (b *reorderBasis) scan(row pgx.Row) error {
	return row.Scan(&b.storeID, &b.storeName, &b.productID, &b.productName, &b.price, &b.stock, &b.nextGap, &b.orderableGap,
		&b.daily, &b.upper, &b.noUpper, &b.arrivalDays, &b.arrivalUnit)
}

// arrivals は、予測と同じ日の並びの、その日の朝に届く数と、その合計（発注済みの数）。
func (b *reorderBasis) arrivals() ([]int, int) {
	daily := make([]int, len(b.daily))
	total := 0
	for k, day := range b.arrivalDays {
		if day >= 1 && day <= len(daily) {
			daily[day-1] += b.arrivalUnit[k]
			total += b.arrivalUnit[k]
		}
	}
	return daily, total
}

// row は、発注点と比べた結果 reordering から、一覧の 1 行を組む（History は入れない）。在庫の推移の今日の数も、この行から取る。
func (b *reorderBasis) row(asOf time.Time, arrivals []int, onOrder int, reordering analytics.Reordering) analytics.ReorderRow {
	risk, tier, from := analytics.StockState(b.stock, arrivals, b.daily, b.upper)
	return analytics.ReorderRow{
		StoreID: b.storeID, StoreName: b.storeName, ProductID: b.productID, ProductName: b.productName,
		Stock: b.stock, OnOrder: onOrder, ReorderPoint: reordering.ReorderPoint, Shortfall: reordering.Shortfall,
		NextDelivery: asOf.AddDate(0, 0, b.nextGap), NextOrderableDelivery: asOf.AddDate(0, 0, b.orderableGap),
		StockoutExpected: reordering.StockoutExpected,
		LostSales:        analytics.ProjectArrivals(b.stock, arrivals, b.daily).Shortage * b.price,
		Forecast:         b.daily, Arrivals: arrivals, ReorderPoints: analytics.DailyReorderPoints(b.daily, b.upper),
		StockoutRisk: risk, RiskTier: tier, RiskFrom: analytics.RiskDay(asOf, from),
	}
}

// ReorderPoints は、予測を作った日（ふだんは、データの最後の日）の在庫 ＋ 発注済みの数が発注点以下の、店舗 × 商品を、機会ロスの見込みの大きい順に返す
// （docs/adr/0053-reorder-point.md・docs/adr/0066-order-lead-time.md）。発注点は、次に発注できる入庫の前の日までの二乗和（analytics.Reorder）。
// store の扱いと、出せないときは Outlook と同じ（analytics.ErrNoOutlook）。95% 点のない回（マイグレーション 018 より前に作った予測）も、出せない。
func (s *Sales) ReorderPoints(ctx context.Context, store *int) (analytics.ReorderReport, error) {
	basis, found, err := s.reorderRows(ctx, store)
	if err != nil {
		return analytics.ReorderReport{}, err
	}
	asOf := basis.asOf
	report := analytics.ReorderReport{AsOf: asOf, StockThrough: basis.stockThrough, Total: len(found)}
	for _, row := range found {
		// 欠品中・高・中・低・それ以外は重ならない（docs/adr/0069-stockout-terms.md）
		switch row.RiskTier {
		case analytics.RiskOut:
			report.OutOfStock++
			if len(report.TopOut) < analytics.TopRows {
				report.TopOut = append(report.TopOut, row)
			}
		case analytics.RiskHigh:
			report.HighRisk++
			if len(report.TopRisk) < analytics.TopRows {
				report.TopRisk = append(report.TopRisk, analytics.StockoutItem{ReorderRow: row})
			}
		case analytics.RiskMedium:
			report.MediumRisk++
		case analytics.RiskLow:
			report.LowRisk++
		}
	}
	report.Rows = found[:min(len(found), analytics.ReorderRows)]
	// 発注の期限は、チャットの答えと同じ計算（docs/adr/0081-ask-about-stockout-risk.md）
	if err := s.addStockoutRecords(ctx, asOf, report.TopRisk); err != nil {
		return analytics.ReorderReport{}, err
	}
	var shown []*analytics.ReorderRow
	for i := range report.Rows {
		shown = append(shown, &report.Rows[i])
	}
	for i := range report.TopRisk {
		shown = append(shown, &report.TopRisk[i].ReorderRow)
	}
	for i := range report.TopOut {
		shown = append(shown, &report.TopOut[i])
	}
	if err := s.addStockHistory(ctx, asOf, shown); err != nil {
		return analytics.ReorderReport{}, err
	}
	return report, nil
}

// reorderRows は、土台（予測を作った日ほか）と、発注点以下の組の全部を、発注点の一覧の並びで返す（History は入れない）。
func (s *Sales) reorderRows(ctx context.Context, store *int) (outlookBasis, []analytics.ReorderRow, error) {
	base, err := s.outlookBasis(ctx, store)
	if err != nil {
		return outlookBasis{}, nil, err
	}

	rows, err := s.pool.Query(ctx, reorderSQL("($3::int IS NULL OR i.store_id = $3)"), base.runID, base.asOf, base.store)
	if err != nil {
		return outlookBasis{}, nil, fmt.Errorf("発注点を調べられません: %w", err)
	}
	defer rows.Close()

	var found []analytics.ReorderRow
	for rows.Next() {
		var basis reorderBasis
		if err := basis.scan(rows); err != nil {
			return outlookBasis{}, nil, fmt.Errorf("発注点を読めません: %w", err)
		}
		if basis.noUpper { // 95% 点のない回。発注点が出せないので、出さない
			return outlookBasis{}, nil, analytics.ErrNoOutlook
		}
		arrivals, onOrder := basis.arrivals()
		if reordering := analytics.Reorder(basis.stock, arrivals, basis.daily, basis.upper); reordering.Below {
			found = append(found, basis.row(base.asOf, arrivals, onOrder, reordering))
		}
	}
	if err := rows.Err(); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return outlookBasis{}, nil, fmt.Errorf("発注点を読めません: %w", err)
	}
	slices.SortFunc(found, analytics.CompareReorder)
	return base, found, nil
}

// addStockHistory は、出す行の組だけ、直近 analytics.HistoryDays 日の終わりの在庫を足す（行のグラフ用。docs/adr/0053-reorder-point.md）。
func (s *Sales) addStockHistory(ctx context.Context, asOf time.Time, rows []*analytics.ReorderRow) error {
	if len(rows) == 0 {
		return nil
	}
	stores, products := make([]int32, len(rows)), make([]int32, len(rows))
	for i, row := range rows {
		stores[i], products[i] = int32(row.StoreID), int32(row.ProductID)
	}
	found, err := s.pool.Query(ctx, `
		SELECT i.store_id::int, i.product_id, array_agg(i.stock_end ORDER BY i.day_date)::int[]
		FROM inventory_daily i
		WHERE i.day_date > $1::date - $2::int AND i.day_date <= $1::date
		  AND (i.store_id, i.product_id) IN (SELECT s, p FROM unnest($3::int[], $4::int[]) AS t(s, p))
		GROUP BY i.store_id, i.product_id`, asOf, analytics.HistoryDays, stores, products)
	if err != nil {
		return fmt.Errorf("在庫の推移を調べられません: %w", err)
	}
	defer found.Close()
	type pair struct{ store, product int }
	history := map[pair][]int{}
	for found.Next() {
		var store, product int
		var days []int
		if err := found.Scan(&store, &product, &days); err != nil {
			return fmt.Errorf("在庫の推移を読めません: %w", err)
		}
		history[pair{store, product}] = days
	}
	if err := found.Err(); err != nil {
		return fmt.Errorf("在庫の推移を読めません: %w", err)
	}
	for _, row := range rows {
		row.History = history[pair{row.StoreID, row.ProductID}]
	}
	return nil
}
