package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/analytics/postgres"
)

// T-682 T-684: 切れるおそれが高い組を、発注点の一覧と同じ計算・同じ並びで、全部返す（docs/adr/0081-ask-about-stockout-risk.md）。
// withReorder で「高」の 3 組: 池袋店・渋谷店・新宿店の牛乳（失う売上 600・200・200 円。T-498）。新宿店の緑茶は「低」なので入らない。
// 発注の期限は、次に発注できる入庫（12-02・12-04・12-03）の、入荷までの日数（表が空なら 1 日）だけ前の日
func TestStockoutRisksMatchTheReorderList(t *testing.T) {
	sales := postgres.NewSales(withReorder(t))
	report, err := sales.StockoutRisks(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	list, err := sales.ReorderPoints(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !report.AsOf.Equal(date("2026-11-30")) || len(report.Items) != list.HighRisk {
		t.Fatalf("在庫の日 %v、%d 件（一覧の「高」は %d 件）", report.AsOf, len(report.Items), list.HighRisk)
	}
	for i, want := range []struct {
		store, orderBy string
		lost           int
	}{{"池袋店", "2026-12-01", 600}, {"渋谷店", "2026-12-03", 200}, {"新宿店", "2026-12-02", 200}} {
		got := report.Items[i]
		if got.StoreName != want.store || got.ProductName != "牛乳 1L" || got.LostSales != want.lost || got.Category != "飲料" || got.OrderBy.Format(time.DateOnly) != want.orderBy {
			t.Errorf("%d 件目: %+v（期待は %+v）", i+1, got, want)
		}
	}
}

// T-682: 一覧が 20 件で切るときも、全部を返す
func TestStockoutRisksAreNotCutAtTwenty(t *testing.T) {
	pool := withReorder(t)
	exec(t, pool, `
		INSERT INTO products (product_id, product_name, category_id, base_price) SELECT 300 + n, '試し ' || n, 1, 100 FROM generate_series(1, 25) n;
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) SELECT '2026-11-30', 1, 300 + n, 1, 0, false FROM generate_series(1, 25) n;
		INSERT INTO forecasts (run_id, store_id, product_id, target_date, predicted_units, upper_units)
		SELECT (SELECT max(run_id) FROM forecast_runs), 1, 300 + n, day::date, 9, 10 FROM generate_series(1, 25) n, generate_series(timestamp '2026-12-01', timestamp '2026-12-28', interval '1 day') AS day;`)
	report, err := postgres.NewSales(pool).StockoutRisks(context.Background(), nil)
	if err != nil || len(report.Items) != 28 {
		t.Errorf("%d 件（期待は 28）: %v", len(report.Items), err)
	}
}

// T-683: 理由は、直近 7 日（11-24〜11-30）の記録で決める。届くはずの日の入庫が 0 の発注だけを、届かなかったと数える。
// 池袋店: 11-24 に届くはずの 9 個と 11-28 の 5 個が届かなかった。渋谷店: 11-23（8 日前）に届かなかった分は数えず、直近 7 日に 1 日 6 個で、前の 4 週間の 5 個の 1.2 倍。
// 新宿店: 11-26 に届いていて、売れ方も同じ
func TestStockoutRisksSayWhyFromTheRecords(t *testing.T) {
	pool := withReorder(t)
	exec(t, pool, `
		DELETE FROM sales_daily WHERE product_id = 101 AND day_date > '2026-10-26';
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount, on_promotion)
		SELECT day::date, s, 101, u.units, 200, u.units * 200, false
		FROM generate_series(1, 3) s, generate_series(timestamp '2026-10-27', timestamp '2026-11-30', interval '1 day') AS day,
		     LATERAL (SELECT CASE WHEN s = 2 AND day >= '2026-11-24' THEN 6 ELSE 5 END AS units) u;
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES
		  ('2026-11-24', 3, 101, 5, 0, false), ('2026-11-28', 3, 101, 5, 0, false), ('2026-11-23', 2, 101, 5, 0, false), ('2026-11-26', 1, 101, 5, 12, false)
		ON CONFLICT (day_date, store_id, product_id) DO UPDATE SET received = excluded.received;
		INSERT INTO purchase_orders (day_date, store_id, product_id, arrives_on, units) VALUES
		  ('2026-11-23', 3, 101, '2026-11-24', 9), ('2026-11-27', 3, 101, '2026-11-28', 5), ('2026-11-22', 2, 101, '2026-11-23', 7), ('2026-11-25', 1, 101, '2026-11-26', 12);`)
	report, err := postgres.NewSales(pool).StockoutRisks(context.Background(), nil)
	if err != nil || len(report.Items) != 3 {
		t.Fatalf("%+v %v", report.Items, err)
	}
	ikebukuro, shibuya, shinjuku := report.Items[0], report.Items[1], report.Items[2]
	if ikebukuro.Reason != analytics.MissedDelivery || ikebukuro.MissedUnits != 14 || ikebukuro.MissedOn.Format(time.DateOnly) != "2026-11-28" {
		t.Errorf("池袋店: %+v", ikebukuro)
	}
	if shibuya.Reason != analytics.SellingFast || shibuya.MissedUnits != 0 || !shibuya.MissedOn.IsZero() || shibuya.WeekUnits != 6 || shibuya.UsualUnits != 5 {
		t.Errorf("渋谷店: %+v", shibuya)
	}
	if shinjuku.Reason != analytics.LittleMargin || shinjuku.MissedUnits != 0 {
		t.Errorf("新宿店: %+v", shinjuku)
	}
}

// T-685: 店舗を指定したときと店長は、その店舗だけ。店長がほかの店舗を指定したら断る。在庫と予測がそろわないときは、発注点と同じく出せない
func TestStockoutRisksAreScopedToTheStore(t *testing.T) {
	sales := postgres.NewSales(withReorder(t))
	three := 3
	shinjuku := access.Limit(context.Background(), access.Store{ID: 1, Name: "新宿店"})
	for name, c := range map[string]struct {
		ctx   context.Context
		store *int
		want  int
	}{"本部が池袋店を指定": {context.Background(), &three, 3}, "店長": {shinjuku, nil, 1}} {
		report, err := sales.StockoutRisks(c.ctx, c.store)
		if err != nil || len(report.Items) != 1 || report.Items[0].StoreID != c.want {
			t.Errorf("%s: %+v %v", name, report.Items, err)
		}
	}
	if _, err := sales.StockoutRisks(shinjuku, &three); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("店長が、ほかの店舗を指定したとき: %v", err)
	}
	old := withReorder(t)
	exec(t, old, `UPDATE forecast_runs SET trained_until = '2026-11-29'`)
	if _, err := postgres.NewSales(old).StockoutRisks(context.Background(), nil); !errors.Is(err, analytics.ErrNoOutlook) {
		t.Errorf("予測の日が在庫の日と違うとき: %v", err)
	}
}
