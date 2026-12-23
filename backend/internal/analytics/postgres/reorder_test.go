package postgres_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/analytics/postgres"
	"storechat/internal/dbtest"
)

// withReorder は、withOutlook（欠品の見込みと同じ在庫・入庫の予定・予測）に、直近 56 日（2026-10-06〜11-30）の販売数と、緑茶の予測を足した DB を作る。
//
//	新宿店の牛乳: 56 日とも 2 個（標準偏差 0）。次の入庫まで 2 日で、売れる見込み 4。発注点 4.0。在庫 3 → 下回り・欠品の見込み
//	池袋店の牛乳: 11-03〜11-30 の 28 日だけ 4 個で、あとの 28 日は行がない（0 個として数える）。標準偏差 約 2.02。次の入庫まで 1 日で、売れる見込み 4。
//	  安全在庫 1.65 × 2.02 × √1 ＝ 約 3.33、発注点 約 7.33。在庫 1 → 下回り・欠品の見込み
//	新宿店の緑茶: 11-03〜11-30 の 28 日だけ 10 個。標準偏差 約 5.05。1 日 1 個の予測で、売れる見込み 2。安全在庫 1.65 × 5.05 × √2 ＝ 約 11.77、発注点 約 13.77。
//	  在庫 12（今回、50 から直す）→ 下回りだが、欠品の見込みではない
//	池袋店の緑茶: 在庫 100、予測も販売もない。発注点 0 → 下回りではない
//	渋谷店の牛乳: 次の入庫が翌日なので、在庫 1 でも出ない
func withReorder(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := withOutlook(t)
	exec(t, pool, `
		DELETE FROM sales_daily WHERE day_date > '2026-10-05';
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday)
		SELECT day::date, extract(isodow FROM day)::int, false, false
		FROM generate_series(timestamp '2026-10-06', timestamp '2026-11-30', interval '1 day') AS day
		ON CONFLICT DO NOTHING;
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount)
		SELECT day::date, 1, 101, 2, 200, 400 FROM generate_series(timestamp '2026-10-06', timestamp '2026-11-30', interval '1 day') AS day;
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount)
		SELECT day::date, 3, 101, 4, 200, 800 FROM generate_series(timestamp '2026-11-03', timestamp '2026-11-30', interval '1 day') AS day;
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount)
		SELECT day::date, 1, 102, 10, 150, 1500 FROM generate_series(timestamp '2026-11-03', timestamp '2026-11-30', interval '1 day') AS day;
		UPDATE inventory_daily SET stock_end = 12 WHERE day_date = '2026-11-30' AND store_id = 1 AND product_id = 102;
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES ('2026-11-30', 3, 102, 100, 0, false);
		INSERT INTO forecasts (run_id, store_id, product_id, target_date, predicted_units)
		SELECT (SELECT max(run_id) FROM forecast_runs), 1, 102, day::date, 1
		FROM generate_series(timestamp '2026-12-01', timestamp '2026-12-28', interval '1 day') AS day;`)
	return pool
}

// T-410 T-411 T-412 T-439: 発注点以下の組だけを、失う売上の見込みの多い順に返す。次の入庫が翌日の組は出ない。欠品の見込みの組には印が付く。
// 失う売上の見込みは、足りない数 × 基準価格（牛乳は 200 円）。池袋店の牛乳は 4 − 1 ＝ 3 個で 600 円、新宿店の牛乳は 4 − 3 ＝ 1 個で 200 円、新宿店の緑茶は足りるので 0 円。
// 池袋店の牛乳は、販売のない日を 0 個として数えないと、標準偏差が 0 になり、発注点が 4.0 になってしまう
func TestReorderPointsListsWhatIsAtOrBelowTheReorderPoint(t *testing.T) {
	report, err := postgres.NewSales(withReorder(t)).ReorderPoints(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.AsOf.Format(time.DateOnly) != "2026-11-30" || report.Total != 3 || len(report.Rows) != 3 {
		t.Fatalf("在庫の日 %v、全部で %d 件、行 %d 件: %+v", report.AsOf, report.Total, len(report.Rows), report.Rows)
	}
	want := []analytics.ReorderRow{
		{StoreID: 3, StoreName: "池袋店", ProductID: 101, ProductName: "牛乳 1L", Stock: 1, ReorderPoint: 7.3, Shortfall: 7,
			NextDelivery: date("2026-12-02"), StockoutExpected: true, LostSales: 600},
		{StoreID: 1, StoreName: "新宿店", ProductID: 101, ProductName: "牛乳 1L", Stock: 3, ReorderPoint: 4, Shortfall: 1,
			NextDelivery: date("2026-12-03"), StockoutExpected: true, LostSales: 200},
		{StoreID: 1, StoreName: "新宿店", ProductID: 102, ProductName: "緑茶 500ml", Stock: 12, ReorderPoint: 13.8, Shortfall: 2,
			NextDelivery: date("2026-12-03"), StockoutExpected: false, LostSales: 0},
	}
	for i, row := range report.Rows {
		row.History, row.Forecast = nil, nil // グラフ用の 2 つは、T-420 で確かめる
		if !reflect.DeepEqual(row, want[i]) {
			t.Errorf("%d 行目:\n得た %+v\n期待 %+v", i+1, row, want[i])
		}
	}
}

// T-420: 行には、グラフ用に、直近 14 日の終わりの在庫（古い順。最後が今の在庫）と、次の入庫の前の日までの日ごとの予測が付く。14 日より前の在庫は入らない
func TestReorderPointsCarryTheStockHistoryAndTheDailyForecast(t *testing.T) {
	pool := withReorder(t)
	// 池袋店の牛乳の在庫: 11-10 は 14 日より前（入らない）。11-17 は 14 日の最初の日（入る）。11-30 は withOutlook の 1
	exec(t, pool, `
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES
		  ('2026-11-10', 3, 101, 7, 0, false), ('2026-11-17', 3, 101, 8, 0, false),
		  ('2026-11-28', 3, 101, 5, 0, false), ('2026-11-29', 3, 101, 2, 0, false);`)
	report, err := postgres.NewSales(pool).ReorderPoints(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	byPair := map[[2]int]analytics.ReorderRow{}
	for _, row := range report.Rows {
		byPair[[2]int{row.StoreID, row.ProductID}] = row
	}
	ikebukuro, shinjuku := byPair[[2]int{3, 101}], byPair[[2]int{1, 101}]
	if want := []int{8, 5, 2, 1}; !slices.Equal(ikebukuro.History, want) {
		t.Errorf("池袋店の牛乳の在庫の推移 = %v、期待 %v", ikebukuro.History, want)
	}
	if want := []float64{4}; !slices.Equal(ikebukuro.Forecast, want) { // 次の入庫は 12-02。予測は 12-01 だけ
		t.Errorf("池袋店の牛乳の予測 = %v、期待 %v", ikebukuro.Forecast, want)
	}
	if want := []float64{2, 2}; !slices.Equal(shinjuku.Forecast, want) { // 次の入庫は 12-03。予測は 12-01・12-02
		t.Errorf("新宿店の牛乳の予測 = %v、期待 %v", shinjuku.Forecast, want)
	}
	if got := shinjuku.History[len(shinjuku.History)-1]; got != shinjuku.Stock {
		t.Errorf("在庫の推移の最後 = %d、今の在庫 %d", got, shinjuku.Stock)
	}
}

// T-413: 行は 20 件までで、全部の件数も返す
func TestReorderPointsReturnsTwentyRowsAndTheTotal(t *testing.T) {
	pool := withOutlook(t)
	// 新宿店に、在庫 0 の商品を 25 個足す。1 日 n 個の予測で、2 日分の 2n 個が発注点（販売の行がなく、標準偏差は 0）。不足の目安は 2n
	exec(t, pool, `
		INSERT INTO products (product_id, product_name, category_id, base_price) SELECT 200 + n, '品' || n, 1, 100 FROM generate_series(1, 25) n;
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out)
		SELECT '2026-11-30', 1, 200 + n, 0, 0, true FROM generate_series(1, 25) n;
		INSERT INTO forecasts (run_id, store_id, product_id, target_date, predicted_units)
		SELECT (SELECT max(run_id) FROM forecast_runs), 1, 200 + n, day::date, n
		FROM generate_series(1, 25) n, generate_series(timestamp '2026-12-01', timestamp '2026-12-28', interval '1 day') AS day;`)

	report, err := postgres.NewSales(pool).ReorderPoints(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total < 27 || len(report.Rows) != 20 {
		t.Fatalf("全部で %d 件、行 %d 件（27 件以上と 20 行のはず）", report.Total, len(report.Rows))
	}
	if first, last := report.Rows[0], report.Rows[19]; first.Shortfall != 50 || first.ProductID != 225 || last.Shortfall != 12 || last.ProductID != 206 {
		t.Errorf("不足の目安の多い順になっていません: 先頭 %+v、20 行目 %+v", first, last)
	}
}

// T-440: 全部の件数のほかに、欠品中（今の在庫が 0）と入庫までに切れる（欠品の見込みで、在庫が 0 でない）の件数を、20 件に切る前の全部から数える。
// withReorder の 3 組（入庫までに切れる 2・もつ 1）に、在庫 0 の商品を新宿店に 25 個足す（T-413 と同じ形。1 日 n 個の予測で、失う売上は 2n × 100 円）
func TestReorderPointsCountTheStatusesBeforeCutting(t *testing.T) {
	pool := withReorder(t)
	exec(t, pool, `
		INSERT INTO products (product_id, product_name, category_id, base_price) SELECT 200 + n, '品' || n, 1, 100 FROM generate_series(1, 25) n;
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out)
		SELECT '2026-11-30', 1, 200 + n, 0, 0, true FROM generate_series(1, 25) n;
		INSERT INTO forecasts (run_id, store_id, product_id, target_date, predicted_units)
		SELECT (SELECT max(run_id) FROM forecast_runs), 1, 200 + n, day::date, n
		FROM generate_series(1, 25) n, generate_series(timestamp '2026-12-01', timestamp '2026-12-28', interval '1 day') AS day;`)

	report, err := postgres.NewSales(pool).ReorderPoints(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 28 || report.OutOfStock != 25 || report.RunsOut != 2 || len(report.Rows) != 20 {
		t.Errorf("全部 %d・欠品中 %d・入庫までに切れる %d・行 %d（28・25・2・20 のはず）", report.Total, report.OutOfStock, report.RunsOut, len(report.Rows))
	}
	if first := report.Rows[0]; first.ProductID != 225 || first.LostSales != 5000 {
		t.Errorf("先頭は、失う売上 5,000 円の品25 のはず: %+v", first)
	}
}

// T-414: 予測がないとき、予測を作った日が在庫の最後の日と違うとき、在庫がないときは、出せない（古い予測と今の在庫を比べない）
func TestReorderPointsNeedAForecastFromTheLastInventoryDay(t *testing.T) {
	cases := map[string]func(*testing.T) *pgxpool.Pool{
		"予測の実行がない": func(t *testing.T) *pgxpool.Pool {
			pool := withReorder(t)
			exec(t, pool, `DELETE FROM forecast_runs`)
			return pool
		},
		"予測を作った日が、在庫の最後の日と違う": func(t *testing.T) *pgxpool.Pool {
			pool := withReorder(t)
			exec(t, pool, `UPDATE forecast_runs SET trained_until = '2026-11-29'`)
			return pool
		},
		"在庫がない": dbtest.WithFixture,
	}
	for name, setup := range cases {
		_, err := postgres.NewSales(setup(t)).ReorderPoints(context.Background(), nil)
		if !errors.Is(err, analytics.ErrNoOutlook) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// T-415: 店長には担当の店舗だけが返り、ほかの店舗を指定すると断る。本部は、店舗を選べる
func TestReorderPointsAreScopedToTheManagersStore(t *testing.T) {
	sales := postgres.NewSales(withReorder(t))
	one, three := 1, 3
	shinjuku := access.Limit(context.Background(), access.Store{ID: 1, Name: "新宿店"})

	storeIDs := func(ctx context.Context, store *int) []int {
		t.Helper()
		report, err := sales.ReorderPoints(ctx, store)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int
		for _, row := range report.Rows {
			ids = append(ids, row.StoreID)
		}
		return ids
	}
	if got := storeIDs(shinjuku, nil); len(got) != 2 || got[0] != 1 || got[1] != 1 {
		t.Errorf("店長（指定なし）: %v", got)
	}
	if got := storeIDs(shinjuku, &one); len(got) != 2 {
		t.Errorf("店長（担当の店舗を指定）: %v", got)
	}
	if _, err := sales.ReorderPoints(shinjuku, &three); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("店長が、ほかの店舗を指定したとき: %v", err)
	}
	if got := storeIDs(context.Background(), &three); len(got) != 1 || got[0] != 3 {
		t.Errorf("本部（池袋店を指定）: %v", got)
	}
	if got := storeIDs(context.Background(), nil); len(got) != 3 {
		t.Errorf("本部（指定なし）: %v", got)
	}
}
