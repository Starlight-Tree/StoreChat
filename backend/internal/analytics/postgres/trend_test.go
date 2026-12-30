package postgres_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/analytics/postgres"
)

// T-471 T-766: 在庫の推移は、店舗 × 商品の 1 組の、直近 28 日の在庫（日付・終わりの在庫・入庫の数・売れた数。古い順。28 日より前は入らない。
// 売上の行が無い日の売れた数は 0）と、
// 次に発注できる入庫の前の日までの予測・日ごとの発注点・届く数を返す。今日の数は、発注点の一覧（withReorder の新宿店の牛乳）と同じ
// （docs/adr/0065-stock-trend.md・docs/adr/0066-order-lead-time.md）
func TestStockTrendReturnsThePairsStockAndForecast(t *testing.T) {
	pool := withReorder(t)
	// 11-02 は 28 日より前（入らない）。11-03 は 28 日の最初の日（入る）
	exec(t, pool, `
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES
		  ('2026-11-02', 1, 101, 9, 0, false), ('2026-11-03', 1, 101, 8, 6, false), ('2026-11-29', 1, 101, 4, 0, false);
		DELETE FROM sales_daily WHERE product_id = 101 AND day_date >= '2026-11-03';
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES
		  ('2026-11-29', 1, 101, 5, 200, 1000), ('2026-11-29', 2, 101, 9, 200, 1800);`)

	trend, err := postgres.NewSales(pool).StockTrend(context.Background(), 1, 101)
	if err != nil {
		t.Fatal(err)
	}
	want := analytics.StockTrend{
		AsOf: date("2026-11-30"), StockThrough: date("2026-11-30"), StoreID: 1, StoreName: "新宿店", ProductID: 101, ProductName: "牛乳 1L", Stock: 3,
		NextDelivery: date("2026-12-03"), NextOrderableDelivery: date("2026-12-03"),
		ReorderPoint: 5.4, Below: true, Shortfall: 3, StockoutExpected: true, LostSales: 200,
		History: []analytics.StockDay{
			{Day: date("2026-11-03"), Stock: 8, Received: 6}, {Day: date("2026-11-29"), Stock: 4, Sold: 5}, {Day: date("2026-11-30"), Stock: 3},
		},
		Forecast: []float64{2, 2}, ReorderPoints: []float64{5.4, 3, 0}, Arrivals: []int{0, 0},
		// T-498: 欠品のリスク。予測 2・95% 点 3 の 2 日で、2 日目の 1 − Φ(−1.5 ÷ (1 ÷ 1.645 × √2)) ＝ 95.9%（1 日目で 20.5% ＝ 12-01 から）
		StockoutRisk: 0.9594889351468588, RiskTier: analytics.RiskHigh, RiskFrom: date("2026-12-01"),
	}
	if !reflect.DeepEqual(trend, want) {
		t.Errorf("得た:\n%+v\n期待:\n%+v", trend, want)
	}
}

// T-471: 発注点より上の組も返す（発注点以下ではない。不足の目安は 0）。池袋店の緑茶は、在庫 100・予測なし（発注点 0）
func TestStockTrendAlsoReturnsPairsAboveTheReorderPoint(t *testing.T) {
	trend, err := postgres.NewSales(withReorder(t)).StockTrend(context.Background(), 3, 102)
	if err != nil {
		t.Fatal(err)
	}
	if trend.Stock != 100 || trend.Below || trend.Shortfall != 0 || trend.StockoutExpected || trend.LostSales != 0 {
		t.Errorf("発注点より上の組: %+v", trend)
	}
}

// T-472: 次の入庫が翌日の組（渋谷店の牛乳。在庫 1・発注済み 10）も、発注点の一覧と同じ窓（次に発注できる 12-04 の前の日まで）・
// 発注済みの数・届く数・発注点で比べる（docs/adr/0066-order-lead-time.md）
func TestStockTrendComparesUpToTheNextOrderableDelivery(t *testing.T) {
	trend, err := postgres.NewSales(withReorder(t)).StockTrend(context.Background(), 2, 101)
	if err != nil {
		t.Fatal(err)
	}
	if trend.NextDelivery != date("2026-12-01") || trend.NextOrderableDelivery != date("2026-12-04") || trend.OnOrder != 10 ||
		trend.ReorderPoint != 15.5 || !trend.Below || trend.Shortfall != 5 || !trend.StockoutExpected || trend.LostSales != 200 ||
		!reflect.DeepEqual(trend.Forecast, []float64{4, 4, 4}) || !reflect.DeepEqual(trend.Arrivals, []int{10, 0, 0}) ||
		!reflect.DeepEqual(trend.ReorderPoints, []float64{15.5, 10.8, 6, 0}) {
		t.Errorf("次の入庫が翌日の組: %+v", trend)
	}
}

// T-473: 組がないとき（analytics.ErrNoItem）、在庫と予測がそろわないとき・予測に 95% 点がないとき（analytics.ErrNoOutlook）は出せない
func TestStockTrendNeedsThePairAndAForecastFromTheLastInventoryDay(t *testing.T) {
	cases := []struct {
		name    string
		setup   func(*testing.T) *pgxpool.Pool
		product int
		want    error
	}{
		{"組がない", withReorder, 999, analytics.ErrNoItem},
		{"予測の実行がない", func(t *testing.T) *pgxpool.Pool {
			pool := withReorder(t)
			exec(t, pool, `DELETE FROM forecast_runs`)
			return pool
		}, 101, analytics.ErrNoOutlook},
		{"予測を作った日が、在庫の最後の日と違う", func(t *testing.T) *pgxpool.Pool {
			pool := withReorder(t)
			exec(t, pool, `UPDATE forecast_runs SET trained_until = '2026-11-29'`)
			return pool
		}, 101, analytics.ErrNoOutlook},
		{"予測に 95% 点がない", func(t *testing.T) *pgxpool.Pool {
			pool := withReorder(t)
			exec(t, pool, `UPDATE forecasts SET upper_units = NULL`)
			return pool
		}, 101, analytics.ErrNoOutlook},
	}
	for _, c := range cases {
		if _, err := postgres.NewSales(c.setup(t)).StockTrend(context.Background(), 1, c.product); !errors.Is(err, c.want) {
			t.Errorf("%s: %v（期待 %v）", c.name, err, c.want)
		}
	}
}

// T-473: 店長は担当の店舗だけ見られる。ほかの店舗を指定すると断る
func TestStockTrendIsScopedToTheManagersStore(t *testing.T) {
	sales := postgres.NewSales(withReorder(t))
	shinjuku := access.Limit(context.Background(), access.Store{ID: 1, Name: "新宿店"})
	if trend, err := sales.StockTrend(shinjuku, 1, 101); err != nil || trend.StoreID != 1 {
		t.Errorf("店長（担当の店舗）: %+v %v", trend, err)
	}
	if _, err := sales.StockTrend(shinjuku, 3, 101); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("店長が、ほかの店舗を指定したとき: %v", err)
	}
}
