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

// withReorder は、withOutlook（欠品の見込みと同じ在庫・入庫の予定・予測）に、日ごとの 95% 点（牛乳は予測の 1.5 倍）と、緑茶の予測と、
// 渋谷店の牛乳の発注済みの 10 個（11-30 に出して 12-01 に届く）を足した DB を作る。入荷までの日数の表は空（どれも 1 日）。
// 11-30 は月曜。発注点は、次に発注できる入庫（今日 ＋ 1 日より後の、最初の入庫）の前の日までの二乗和（docs/adr/0066-order-lead-time.md）。
//
//	新宿店の牛乳: 次に発注できる入庫は 12-03（木）。予測 1 日 2 個・95% 点 3 個 × 2 日で、発注点 4 ＋ √2 ＝ 5.4。在庫 3 → 下回り・欠品の見込み
//	池袋店の牛乳: 12-02（水）。予測 1 日 4 個・95% 点 6 個 × 1 日で、発注点 6.0。在庫 1 → 下回り・欠品の見込み
//	新宿店の緑茶: 予測 1 日 1 個・95% 点 7 個 × 2 日で、発注点 2 ＋ √72 ＝ 10.5。在庫 10（今回、50 から直す）→ 下回りだが、欠品の見込みではない
//	池袋店の緑茶: 在庫 100、予測がない。発注点 0 → 下回りではない
//	渋谷店の牛乳: 次の入庫は 12-01（火）だが、発注はもう出ていて、次に発注できるのは 12-04（金）。予測 1 日 4 個・95% 点 6 個 × 3 日で、
//	  発注点 12 ＋ √12 ＝ 15.5。在庫 1 ＋ 発注済み 10 → 下回り。12-01 の朝に 10 個届き、12-03 に 1 個足りない → 欠品の見込み
func withReorder(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := withOutlook(t)
	exec(t, pool, `
		UPDATE forecasts SET upper_units = predicted_units * 1.5;
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday)
		SELECT day::date, extract(isodow FROM day)::int, false, false
		FROM generate_series(timestamp '2026-10-06', timestamp '2026-11-30', interval '1 day') AS day
		ON CONFLICT DO NOTHING;
		UPDATE inventory_daily SET stock_end = 10 WHERE day_date = '2026-11-30' AND store_id = 1 AND product_id = 102;
		-- 11-27 に届いた発注は、もう在庫に入っているので、発注済みに数えない
		INSERT INTO purchase_orders (day_date, store_id, product_id, arrives_on, units) VALUES
		  ('2026-11-30', 2, 101, '2026-12-01', 10), ('2026-11-26', 2, 101, '2026-11-27', 8);
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES ('2026-11-30', 3, 102, 100, 0, false);
		INSERT INTO forecasts (run_id, store_id, product_id, target_date, predicted_units, upper_units)
		SELECT (SELECT max(run_id) FROM forecast_runs), 1, 102, day::date, 1, 7
		FROM generate_series(timestamp '2026-12-01', timestamp '2026-12-28', interval '1 day') AS day;`)
	return pool
}

// T-410 T-411 T-412 T-439 T-491 T-492 T-493: 今の在庫 ＋ 発注済みの数 が発注点以下の組だけを、失う売上の見込みの多い順に返す。
// 次の入庫が翌日の組も出す。欠品の見込みの組には印が付く。失う売上の見込みは、届く数を足しながら予測で足りない数 × 基準価格（牛乳は 200 円）。
// 池袋店の牛乳は 4 − 1 ＝ 3 個で 600 円。渋谷店の牛乳は 12-03 に 1 個足りず 200 円、新宿店の牛乳は 4 − 3 ＝ 1 個で 200 円（同じなので、
// 不足の目安〔15.5 − 1 − 10 → 5、5.4 − 3 → 3〕の多い順）。新宿店の緑茶は足りるので 0 円
func TestReorderPointsListsWhatIsAtOrBelowTheReorderPoint(t *testing.T) {
	report, err := postgres.NewSales(withReorder(t)).ReorderPoints(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.AsOf.Format(time.DateOnly) != "2026-11-30" || report.Total != 4 || len(report.Rows) != 4 {
		t.Fatalf("在庫の日 %v、全部で %d 件、行 %d 件: %+v", report.AsOf, report.Total, len(report.Rows), report.Rows)
	}
	want := []analytics.ReorderRow{
		{StoreID: 3, StoreName: "池袋店", ProductID: 101, ProductName: "牛乳 1L", Stock: 1, ReorderPoint: 6, Shortfall: 5,
			NextDelivery: date("2026-12-02"), NextOrderableDelivery: date("2026-12-02"), StockoutExpected: true, LostSales: 600},
		{StoreID: 2, StoreName: "渋谷店", ProductID: 101, ProductName: "牛乳 1L", Stock: 1, OnOrder: 10, ReorderPoint: 15.5, Shortfall: 5,
			NextDelivery: date("2026-12-01"), NextOrderableDelivery: date("2026-12-04"), StockoutExpected: true, LostSales: 200},
		{StoreID: 1, StoreName: "新宿店", ProductID: 101, ProductName: "牛乳 1L", Stock: 3, ReorderPoint: 5.4, Shortfall: 3,
			NextDelivery: date("2026-12-03"), NextOrderableDelivery: date("2026-12-03"), StockoutExpected: true, LostSales: 200},
		{StoreID: 1, StoreName: "新宿店", ProductID: 102, ProductName: "緑茶 500ml", Stock: 10, ReorderPoint: 10.5, Shortfall: 1,
			NextDelivery: date("2026-12-03"), NextOrderableDelivery: date("2026-12-03"), StockoutExpected: false, LostSales: 0},
	}
	for i, row := range report.Rows {
		row.History, row.Forecast, row.ReorderPoints, row.Arrivals = nil, nil, nil, nil // グラフ用の 4 つは、T-420・T-470・T-493 で確かめる
		row.StockoutRisk, row.RiskTier, row.RiskFrom = 0, "", time.Time{}               // 欠品のリスクは、T-498 で確かめる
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

// T-470 T-493: 行には、グラフ用に、日ごとの発注点（今日から次に発注できる入庫の前の日まで。最後は 0）と、日ごとの届く数が付く
// （docs/adr/0065-stock-trend.md・docs/adr/0066-order-lead-time.md）。新宿店の牛乳は予測 2 個・95% 点 3 個 × 2 日（12-01・12-02）、
// 池袋店の牛乳は 4 個・6 個 × 1 日（12-01）、渋谷店の牛乳は 4 個・6 個 × 3 日（12-01〜12-03。12-01 に 10 個届く）
func TestReorderPointsCarryTheDailyReorderPoints(t *testing.T) {
	report, err := postgres.NewSales(withReorder(t)).ReorderPoints(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	byPair := map[[2]int]analytics.ReorderRow{}
	for _, row := range report.Rows {
		byPair[[2]int{row.StoreID, row.ProductID}] = row
	}
	if got, want := byPair[[2]int{1, 101}].ReorderPoints, []float64{5.4, 3, 0}; !slices.Equal(got, want) {
		t.Errorf("新宿店の牛乳の日ごとの発注点 = %v、期待 %v", got, want)
	}
	if got, want := byPair[[2]int{3, 101}].ReorderPoints, []float64{6, 0}; !slices.Equal(got, want) {
		t.Errorf("池袋店の牛乳の日ごとの発注点 = %v、期待 %v", got, want)
	}
	shibuya := byPair[[2]int{2, 101}]
	if got, want := shibuya.ReorderPoints, []float64{15.5, 10.8, 6, 0}; !slices.Equal(got, want) { // 12 ＋ √12、8 ＋ √8、4 ＋ 2
		t.Errorf("渋谷店の牛乳の日ごとの発注点 = %v、期待 %v", got, want)
	}
	if got, want := shibuya.Arrivals, []int{10, 0, 0}; !slices.Equal(got, want) {
		t.Errorf("渋谷店の牛乳の日ごとの届く数 = %v、期待 %v", got, want)
	}
	if got := byPair[[2]int{1, 101}].Arrivals; !slices.Equal(got, []int{0, 0}) {
		t.Errorf("新宿店の牛乳の日ごとの届く数 = %v（届く発注はない）", got)
	}
}

// T-413: 行は 20 件までで、全部の件数も返す
func TestReorderPointsReturnsTwentyRowsAndTheTotal(t *testing.T) {
	pool := withOutlook(t)
	// 新宿店に、在庫 0 の商品を 25 個足す。1 日 n 個の予測と 95% 点で、2 日分の 2n 個が発注点。不足の目安は 2n。牛乳の 95% 点は、予測と同じ
	exec(t, pool, `
		UPDATE forecasts SET upper_units = predicted_units;
		INSERT INTO products (product_id, product_name, category_id, base_price) SELECT 200 + n, '品' || n, 1, 100 FROM generate_series(1, 25) n;
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out)
		SELECT '2026-11-30', 1, 200 + n, 0, 0, true FROM generate_series(1, 25) n;
		INSERT INTO forecasts (run_id, store_id, product_id, target_date, predicted_units, upper_units)
		SELECT (SELECT max(run_id) FROM forecast_runs), 1, 200 + n, day::date, n, n
		FROM generate_series(1, 25) n, generate_series(timestamp '2026-12-01', timestamp '2026-12-28', interval '1 day') AS day;`)

	report, err := postgres.NewSales(pool).ReorderPoints(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total < 27 || len(report.Rows) != 20 {
		t.Fatalf("全部で %d 件、行 %d 件（27 件以上と 20 行のはず）", report.Total, len(report.Rows))
	}
	// 次の入庫が翌日の渋谷店の牛乳（在庫 1。予測 ＝ 95% 点 ＝ 4 個 × 3 日で、失う売上 2,200 円・不足 11）も入る（ADR-0066）。
	// 同じ 2,200 円の品11（不足 22）の次になるので、20 行目は品7（不足 14）
	if first, last := report.Rows[0], report.Rows[19]; first.Shortfall != 50 || first.ProductID != 225 || last.Shortfall != 14 || last.ProductID != 207 {
		t.Errorf("不足の目安の多い順になっていません: 先頭 %+v、20 行目 %+v", first, last)
	}
}

// T-512（T-440 を置き換えた。docs/adr/0069-stockout-terms.md）: 全部の件数のほかに、欠品中（今の在庫が 0）と、切れるおそれの段階ごと
// （高・中・低。今の在庫が 1 以上の組だけ）の件数を、20 件に切る前の全部から数える。欠品中・高・中・低・それ以外は重ならず、足すと全部になる。
// withReorder の 4 組（在庫はどれも 1 以上で、高 3・低 1。T-498）に、在庫 0 の商品を新宿店に 25 個足す（T-413 と同じ形。1 日 n 個の予測と 95% 点で、
// 失う売上は 2n × 100 円）。在庫 0 の 25 組は、0 になる確率が 100% でも、高に数えない
func TestReorderPointsCountTheStatesWithoutOverlap(t *testing.T) {
	pool := withReorder(t)
	exec(t, pool, `
		INSERT INTO products (product_id, product_name, category_id, base_price) SELECT 200 + n, '品' || n, 1, 100 FROM generate_series(1, 25) n;
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out)
		SELECT '2026-11-30', 1, 200 + n, 0, 0, true FROM generate_series(1, 25) n;
		INSERT INTO forecasts (run_id, store_id, product_id, target_date, predicted_units, upper_units)
		SELECT (SELECT max(run_id) FROM forecast_runs), 1, 200 + n, day::date, n, n
		FROM generate_series(1, 25) n, generate_series(timestamp '2026-12-01', timestamp '2026-12-28', interval '1 day') AS day;`)

	report, err := postgres.NewSales(pool).ReorderPoints(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 29 || report.OutOfStock != 25 || report.HighRisk != 3 || report.MediumRisk != 0 || report.LowRisk != 1 || len(report.Rows) != 20 {
		t.Errorf("全部 %d・欠品中 %d・高 %d・中 %d・低 %d・行 %d（29・25・3・0・1・20 のはず）",
			report.Total, report.OutOfStock, report.HighRisk, report.MediumRisk, report.LowRisk, len(report.Rows))
	}
	if rest := report.Total - report.OutOfStock - report.HighRisk - report.MediumRisk - report.LowRisk; rest < 0 {
		t.Errorf("欠品中・高・中・低を足すと、全部より %d 多い（重なっている）", -rest)
	}
	if first := report.Rows[0]; first.ProductID != 225 || first.LostSales != 5000 {
		t.Errorf("先頭は、失う売上 5,000 円の品25 のはず: %+v", first)
	}
}

// T-414: 予測がないとき、予測を作った日が在庫の最後の日と違うとき、予測に 95% 点がないとき、在庫がないときは、出せない（古い予測と今の在庫を比べない）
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
		"予測に 95% 点がない（マイグレーション 018 より前に作った回）": func(t *testing.T) *pgxpool.Pool {
			pool := withReorder(t)
			exec(t, pool, `UPDATE forecasts SET upper_units = NULL`)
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
	if got := storeIDs(context.Background(), nil); len(got) != 4 {
		t.Errorf("本部（指定なし）: %v", got)
	}
}

// T-493: 入荷までの日数（lead_times）が 2 日の商品は、今日 ＋ 2 日より後の、最初の入庫まで見る。池袋店（水・土）の牛乳は、
// 12-02（水）が 2 日後なので、次に発注できる入庫は 12-05（土）。次の入庫の日は、今までどおり 12-02（docs/adr/0066-order-lead-time.md）
func TestReorderPointsLookAheadByTheLeadTime(t *testing.T) {
	pool := withReorder(t)
	exec(t, pool, `INSERT INTO lead_times (product_id, lead_days) VALUES (101, 2), (102, 1);`)
	report, err := postgres.NewSales(pool).ReorderPoints(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var ikebukuro analytics.ReorderRow
	for _, row := range report.Rows {
		if row.StoreID == 3 && row.ProductID == 101 {
			ikebukuro = row
		}
	}
	// 予測 4 個・95% 点 6 個 × 4 日（12-01〜12-04）で、発注点 16 ＋ √16 ＝ 20。在庫 1 で、不足の目安 19、失う売上 (16 − 1) × 200 円
	if ikebukuro.NextDelivery != date("2026-12-02") || ikebukuro.NextOrderableDelivery != date("2026-12-05") ||
		ikebukuro.ReorderPoint != 20 || ikebukuro.Shortfall != 19 || ikebukuro.LostSales != 3000 ||
		!slices.Equal(ikebukuro.Forecast, []float64{4, 4, 4, 4}) || !slices.Equal(ikebukuro.Arrivals, []int{0, 0, 0, 0}) {
		t.Errorf("池袋店の牛乳: %+v", ikebukuro)
	}
}
