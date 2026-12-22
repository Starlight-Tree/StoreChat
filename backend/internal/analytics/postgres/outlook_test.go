package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/analytics/postgres"
	"storechat/internal/dbtest"
)

// withOutlook は、既知のデータに、最後の日（2026-11-30。月曜）の在庫と入庫の予定を足した DB を作る。
// 予測は、新宿店の牛乳が 1 日 2 個、池袋店の牛乳が 1 日 4 個（どちらも 12-01〜12-28）。緑茶の予測はない。
//
//	新宿店: 入庫は月・木。次は 12-03（木）。牛乳の在庫 3 → 12-01・12-02 の 4 個を売る見込みで、1 個足りない（12-02 に切れる）。緑茶は在庫 50 で足りる
//	渋谷店: 入庫は火・金。次は 12-01 で、翌日。牛乳の在庫 1 でも、出ない
//	池袋店: 入庫は水・土。次は 12-02。牛乳の在庫 1 → 12-01 の 4 個を売る見込みで、3 個足りない（12-01 に切れる）
func withOutlook(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.WithFixture(t)
	exec(t, pool, `
		INSERT INTO stores (store_id, store_name, region_id, location_type) VALUES (3, '池袋店', 1, 'station');
		INSERT INTO delivery_schedules (store_id, category_id, day_of_week) VALUES
		  (1, 1, 1), (1, 1, 4), (2, 1, 2), (2, 1, 5), (3, 1, 3), (3, 1, 6);
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES
		  ('2026-11-30', 1, 101, 3, 0, false), ('2026-11-30', 1, 102, 50, 0, false),
		  ('2026-11-30', 2, 101, 1, 0, false), ('2026-11-30', 3, 101, 1, 0, false);
		INSERT INTO forecasts (run_id, store_id, product_id, target_date, predicted_units)
		SELECT (SELECT max(run_id) FROM forecast_runs), 3, 101, day::date, 4
		FROM generate_series(timestamp '2026-12-01', timestamp '2026-12-28', interval '1 day') AS day;`)
	return pool
}

func date(value string) time.Time {
	day, err := time.Parse(time.DateOnly, value)
	if err != nil {
		panic(err)
	}
	return day
}

// T-401: 欠品の見込みは、今の在庫と、次の入庫の前の日までの予測の合計を比べ、予測のほうが多い組だけを、足りない数の多い順に返す。次の入庫が翌日の組は出ない
func TestOutlookListsWhatRunsOutBeforeTheNextDelivery(t *testing.T) {
	report, err := postgres.NewSales(withOutlook(t)).Outlook(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.AsOf.Format(time.DateOnly) != "2026-11-30" || report.Total != 2 || len(report.Rows) != 2 {
		t.Fatalf("在庫の日 %v、全部で %d 件、行 %d 件: %+v", report.AsOf, report.Total, len(report.Rows), report.Rows)
	}
	want := []analytics.OutlookRow{
		{StoreID: 3, StoreName: "池袋店", ProductID: 101, ProductName: "牛乳 1L", Stock: 1, NextDelivery: date("2026-12-02"),
			ExpectedUnits: 4, Shortage: 3, RunsOutOn: date("2026-12-01")},
		{StoreID: 1, StoreName: "新宿店", ProductID: 101, ProductName: "牛乳 1L", Stock: 3, NextDelivery: date("2026-12-03"),
			ExpectedUnits: 4, Shortage: 1, RunsOutOn: date("2026-12-02")},
	}
	for i, row := range report.Rows {
		if row != want[i] {
			t.Errorf("%d 行目:\n得た %+v\n期待 %+v", i+1, row, want[i])
		}
	}
}

// T-403: 行は 20 件までで、全部の件数も返す
func TestOutlookReturnsTwentyRowsAndTheTotal(t *testing.T) {
	pool := withOutlook(t)
	// 新宿店に、在庫 0 の商品を 25 個足す。1 日 n 個の予測で、12-01・12-02 の 2n 個が足りない
	exec(t, pool, `
		INSERT INTO products (product_id, product_name, category_id, base_price) SELECT 200 + n, '品' || n, 1, 100 FROM generate_series(1, 25) n;
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out)
		SELECT '2026-11-30', 1, 200 + n, 0, 0, true FROM generate_series(1, 25) n;
		INSERT INTO forecasts (run_id, store_id, product_id, target_date, predicted_units)
		SELECT (SELECT max(run_id) FROM forecast_runs), 1, 200 + n, day::date, n
		FROM generate_series(1, 25) n, generate_series(timestamp '2026-12-01', timestamp '2026-12-28', interval '1 day') AS day;`)

	report, err := postgres.NewSales(pool).Outlook(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if report.Total != 27 || len(report.Rows) != 20 {
		t.Fatalf("全部で %d 件、行 %d 件（27 件と 20 行のはず）", report.Total, len(report.Rows))
	}
	if first, last := report.Rows[0], report.Rows[19]; first.Shortage != 50 || first.ProductID != 225 || last.Shortage != 12 || last.ProductID != 206 {
		t.Errorf("足りない数の多い順になっていません: 先頭 %+v、20 行目 %+v", first, last)
	}
}

// T-404: 予測がないとき、予測を作った日が在庫の最後の日と違うとき、在庫がないときは、出せない（古い予測と今の在庫を比べない）
func TestOutlookNeedsAForecastFromTheLastInventoryDay(t *testing.T) {
	cases := map[string]func(*testing.T) *pgxpool.Pool{
		"予測の実行がない": func(t *testing.T) *pgxpool.Pool {
			pool := withOutlook(t)
			exec(t, pool, `DELETE FROM forecast_runs`)
			return pool
		},
		"予測を作った日が、在庫の最後の日と違う": func(t *testing.T) *pgxpool.Pool {
			pool := withOutlook(t)
			exec(t, pool, `UPDATE forecast_runs SET trained_until = '2026-11-29'`)
			return pool
		},
		"在庫がない": dbtest.WithFixture,
	}
	for name, setup := range cases {
		_, err := postgres.NewSales(setup(t)).Outlook(context.Background(), nil)
		if !errors.Is(err, analytics.ErrNoOutlook) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// T-405: 店長には担当の店舗だけが返り、ほかの店舗を指定すると断る。本部は、店舗を選べる
func TestOutlookIsScopedToTheManagersStore(t *testing.T) {
	sales := postgres.NewSales(withOutlook(t))
	one, three := 1, 3
	shinjuku := access.Limit(context.Background(), access.Store{ID: 1, Name: "新宿店"})

	storeIDs := func(ctx context.Context, store *int) []int {
		t.Helper()
		report, err := sales.Outlook(ctx, store)
		if err != nil {
			t.Fatal(err)
		}
		var ids []int
		for _, row := range report.Rows {
			ids = append(ids, row.StoreID)
		}
		return ids
	}
	if got := storeIDs(shinjuku, nil); len(got) != 1 || got[0] != 1 {
		t.Errorf("店長（指定なし）: %v", got)
	}
	if got := storeIDs(shinjuku, &one); len(got) != 1 || got[0] != 1 {
		t.Errorf("店長（担当の店舗を指定）: %v", got)
	}
	if _, err := sales.Outlook(shinjuku, &three); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("店長が、ほかの店舗を指定したとき: %v", err)
	}
	if got := storeIDs(context.Background(), &three); len(got) != 1 || got[0] != 3 {
		t.Errorf("本部（池袋店を指定）: %v", got)
	}
	if got := storeIDs(context.Background(), nil); len(got) != 2 {
		t.Errorf("本部（指定なし）: %v", got)
	}
}
