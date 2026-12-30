package postgres_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/analytics/postgres"
)

// T-767: 商品 1 つの、店舗ごとの在庫の推移は、店舗ごとに、1 組の在庫の推移と同じ値を返す（docs/adr/0092-stock-trend-stores.md）。
// 並びは、機会ロスの見込みの大きい順（池袋店 600 円）。同じ 200 円の 2 店舗は、欠品リスクの高い順（新宿店 95.9%、渋谷店は発注済みの 10 個が届くので、それより低い）
func TestStoreTrendsReturnsEveryStoreOfTheProduct(t *testing.T) {
	pool := withReorder(t)
	// 過去の在庫と、売れた数。店舗ごとに違う値にして、ほかの店舗の行が混ざらないことを見る
	exec(t, pool, `
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES
		  ('2026-11-02', 1, 101, 9, 0, false), ('2026-11-03', 1, 101, 8, 6, false), ('2026-11-29', 3, 101, 2, 0, false), ('2026-11-29', 2, 101, 5, 4, false);
		DELETE FROM sales_daily WHERE product_id = 101 AND day_date >= '2026-11-03';
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES
		  ('2026-11-29', 2, 101, 9, 200, 1800), ('2026-11-29', 3, 101, 5, 200, 1000);`)
	sales := postgres.NewSales(pool)

	trends, err := sales.StoreTrends(context.Background(), 101)
	if err != nil {
		t.Fatal(err)
	}
	var stores []int
	for _, trend := range trends {
		stores = append(stores, trend.StoreID)
		one, err := sales.StockTrend(context.Background(), trend.StoreID, 101)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(trend, one) {
			t.Errorf("店舗 %d が、1 組の推移と違います。得た:\n%+v\n期待:\n%+v", trend.StoreID, trend, one)
		}
	}
	if want := []int{3, 1, 2}; !reflect.DeepEqual(stores, want) {
		t.Errorf("店舗の並び = %v、期待 %v", stores, want)
	}
}

// T-767: 過去の発注の日（docs/adr/0091-past-order-points.md）も、店舗ごとに付く
func TestStoreTrendsCarryThePastOrderDays(t *testing.T) {
	pool := withReorder(t)
	// 新宿店の牛乳の入庫は木曜なので、発注の日は水曜（11-25）。その日までのデータで作った回を足す
	exec(t, pool, `
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES ('2026-11-25', 1, 101, 7, 0, false);
		INSERT INTO forecast_runs (method, trained_until) VALUES ('lightgbm', '2026-11-25');
		INSERT INTO forecasts (run_id, store_id, product_id, target_date, predicted_units, upper_units)
		SELECT (SELECT max(run_id) FROM forecast_runs), 1, 101, day::date, 2, 3
		FROM generate_series(timestamp '2026-11-26', timestamp '2026-12-23', interval '1 day') AS day;`)
	trends, err := postgres.NewSales(pool).StoreTrends(context.Background(), 101)
	if err != nil {
		t.Fatal(err)
	}
	days := map[int][]string{}
	for _, trend := range trends {
		for _, order := range trend.OrderDays {
			days[trend.StoreID] = append(days[trend.StoreID], order.Day.Format(time.DateOnly))
		}
	}
	// 渋谷店の牛乳の入庫は火・金なので、今日（11-30。月曜）が発注の日。池袋店は、発注の日に回が無い
	if want := map[int][]string{1: {"2026-11-25"}, 2: {"2026-11-30"}}; !reflect.DeepEqual(days, want) {
		t.Errorf("店舗ごとの、過去の発注の日 = %v、期待 %v", days, want)
	}
}

// T-767: 店長は、担当の店舗だけ
func TestStoreTrendsIsScopedToTheManagersStore(t *testing.T) {
	shinjuku := access.Limit(context.Background(), access.Store{ID: 1, Name: "新宿店"})
	trends, err := postgres.NewSales(withReorder(t)).StoreTrends(shinjuku, 101)
	if err != nil || len(trends) != 1 || trends[0].StoreID != 1 {
		t.Errorf("店長: %+v %v", trends, err)
	}
}

// T-767: その商品の在庫がどの店舗にもないとき（analytics.ErrNoItem）、在庫と予測がそろわないとき・予測に 95% 点がないとき（analytics.ErrNoOutlook）は出せない
func TestStoreTrendsNeedsStockAndAForecast(t *testing.T) {
	cases := []struct {
		name    string
		sql     string
		product int
		want    error
	}{
		{"商品の在庫がない", `SELECT 1`, 999, analytics.ErrNoItem},
		{"予測の実行がない", `DELETE FROM forecast_runs`, 101, analytics.ErrNoOutlook},
		{"予測に 95% 点がない", `UPDATE forecasts SET upper_units = NULL`, 101, analytics.ErrNoOutlook},
	}
	for _, c := range cases {
		pool := withReorder(t)
		exec(t, pool, c.sql)
		if _, err := postgres.NewSales(pool).StoreTrends(context.Background(), c.product); !errors.Is(err, c.want) {
			t.Errorf("%s: %v（期待 %v）", c.name, err, c.want)
		}
	}
}
