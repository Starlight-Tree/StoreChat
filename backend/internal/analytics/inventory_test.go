package analytics_test

import (
	"context"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/domain/analytics"

	adapter "storechat/internal/analytics"
	"storechat/internal/dbtest"
)

// withStock は、既知のデータに、11 月の在庫を足した DB を作る。
// 新宿店: 日ごとの合計は 25 → 5（平均 15、月末 5）。11 月の販売数は 5。
// 渋谷店: 日ごとの合計は 30 → 6（平均 18、月末 6）。11 月の販売数は 9。
func withStock(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.WithFixture(t)
	exec(t, pool, `
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES ('2026-11-29', 7, false, false);
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES
		  ('2026-11-29', 1, 101, 15, 0, true),
		  ('2026-11-29', 1, 102, 10, 0, false),
		  ('2026-11-30', 1, 101, 3, 0, false),
		  ('2026-11-30', 1, 102, 2, 0, true),
		  ('2026-11-29', 2, 101, 30, 0, false),
		  ('2026-11-30', 2, 101, 6, 0, true);`)
	return pool
}

func exec(t *testing.T, pool *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql); err != nil {
		t.Fatal(err)
	}
}

// expectValue は、割り算の結果が want であることを確かめる。
func expectValue(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil || math.Abs(*got-want) > 1e-9 {
		t.Errorf("%s が違います（期待は %v）: %v", name, want, got)
	}
}

func expectMonth(t *testing.T, got time.Time, want string) {
	t.Helper()
	if got.Format("2006-01") != want {
		t.Errorf("月: %s（期待は %s）", got.Format("2006-01"), want)
	}
}

// T-61
func TestTurnoverAndSellThroughByStore(t *testing.T) {
	sales := adapter.NewSales(withStock(t))

	// 月を省くと、データの最終日の月
	report, err := sales.Inventory(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	expectMonth(t, report.Month, "2026-11")
	if len(report.Rows) != 2 {
		t.Fatalf("行の数: %d", len(report.Rows))
	}
	shinjuku, shibuya := report.Rows[0], report.Rows[1]
	if shinjuku.StoreName != "新宿店" || shinjuku.UnitsSold != 5 || shibuya.StoreName != "渋谷店" || shibuya.UnitsSold != 9 {
		t.Errorf("店舗と販売数: %+v %+v", shinjuku, shibuya)
	}
	expectValue(t, "新宿店の回転率", shinjuku.Turnover, 5.0/15)
	expectValue(t, "新宿店の販売率", shinjuku.SellThrough, 5.0/10)
	expectValue(t, "渋谷店の回転率", shibuya.Turnover, 9.0/18)
	expectValue(t, "渋谷店の販売率", shibuya.SellThrough, 9.0/15)
}

// T-62
func TestStockoutDaysAreCountedByProduct(t *testing.T) {
	sales := adapter.NewSales(withStock(t))

	report, err := sales.Stockouts(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	expectMonth(t, report.Month, "2026-11")
	// 欠品の日数は「店舗×日」で数え、多い順に並ぶ
	want := []analytics.ProductStockout{
		{ProductID: 101, ProductName: "牛乳 1L", Days: 2},
		{ProductID: 102, ProductName: "緑茶 500ml", Days: 1},
	}
	if !reflect.DeepEqual(report.Rows, want) {
		t.Errorf("欠品の日数: %+v", report.Rows)
	}
}
