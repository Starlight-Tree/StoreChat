package postgres_test

import (
	"context"
	"fmt"
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/analytics"
	"storechat/internal/analytics/postgres"
)

// addRun は、day までのデータで作った予測の回を足す。渋谷店の牛乳に、翌日から 28 日先まで、同じ予測と 95% 点（SQL の値。空なら NULL）を入れる。
func addRun(t *testing.T, pool *pgxpool.Pool, day string, predicted int, upper string) {
	t.Helper()
	exec(t, pool, fmt.Sprintf(`
		WITH run AS (INSERT INTO forecast_runs (method, trained_until) VALUES ('lightgbm', '%[1]s') RETURNING run_id)
		INSERT INTO forecasts (run_id, store_id, product_id, target_date, predicted_units, upper_units)
		SELECT run_id, 2, 101, date '%[1]s' + n, %[2]d, %[3]s FROM run, generate_series(1, 28) AS n;`, day, predicted, upper))
}

// orderDays は、渋谷店の牛乳の、過去の発注の日。
func orderDays(t *testing.T, pool *pgxpool.Pool) []analytics.OrderDay {
	t.Helper()
	trend, err := postgres.NewSales(pool).StockTrend(context.Background(), 2, 101)
	if err != nil {
		t.Fatal(err)
	}
	return trend.OrderDays
}

// withOrderDays は、withReorder の渋谷店の牛乳（入庫は火・金。入荷まで 1 日なので、発注の日は月・木）に、過去の在庫を足した DB を作る。
// 今日は 11-30（月）。グラフの 28 日は 11-03 から。
func withOrderDays(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := withReorder(t)
	exec(t, pool, `
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES
		  ('2026-10-29', 2, 101, 9, 0, false), ('2026-11-02', 2, 101, 5, 0, false),
		  ('2026-11-25', 2, 101, 4, 0, false), ('2026-11-26', 2, 101, 2, 0, false), ('2026-11-29', 2, 101, 6, 0, false);`)
	return pool
}

// T-761: 過去の発注の日ごとに、その日までのデータで作った新しい回の予測から、発注点（二乗和）・安全在庫（発注点 − 予測の合計）・
// 発注点の線（翌日の予測 ＋ 安全在庫。日数が何日でも、翌日の 1 日分だけ）・
// 在庫 ＋ 発注済み（その日に出した発注も数える）を返す。直近 28 日と、その前の最後の 1 回（docs/adr/0091-past-order-points.md）
func TestStockTrendReturnsThePastOrderDays(t *testing.T) {
	pool := withOrderDays(t)
	addRun(t, pool, "2026-10-29", 2, "2") // 28 日の前の、最後から 2 つ目の発注の日。入らない
	addRun(t, pool, "2026-11-02", 1, "1") // 28 日の前の、最後の発注の日。11-03〜11-05 の 3 日分で、余裕なし
	addRun(t, pool, "2026-11-25", 9, "9") // 発注の日（月・木）ではない。入らない
	addRun(t, pool, "2026-11-26", 9, "9") // 同じ日の、古い回。使わない
	addRun(t, pool, "2026-11-26", 3, "5") // 11-27〜11-30 の 4 日分（次に発注できる入庫は 12-01）。12 ＋ √16 ＝ 16

	want := []analytics.OrderDay{
		{Day: date("2026-11-02"), NextOrderDay: date("2026-11-05"), ReorderPoint: 3, ReorderLine: 1, SafetyStock: 0, StockWithOnOrder: 5},
		{Day: date("2026-11-26"), NextOrderDay: date("2026-11-30"), ReorderPoint: 16, ReorderLine: 7, SafetyStock: 4, StockWithOnOrder: 10}, // 在庫 2 ＋ その日に出した 8
		// 今日。発注点は、今日の発注点（T-472）と同じ
		{Day: date("2026-11-30"), NextOrderDay: date("2026-12-03"), ReorderPoint: 15.5, ReorderLine: 7.5, SafetyStock: 3.5, StockWithOnOrder: 11},
	}
	if got := orderDays(t, pool); !reflect.DeepEqual(got, want) {
		t.Errorf("得た:\n%+v\n期待:\n%+v", got, want)
	}
}

// T-761: 発注の日は、入庫の日の、入荷までの日数だけ前の日（docs/adr/0066-order-lead-time.md）。2 日の商品は、火・金の入庫に、日・水に発注する。
// その日より後に出した発注（11-30 の 10 個）は、数えない
func TestStockTrendCountsTheOrderDayBackByTheLeadTime(t *testing.T) {
	pool := withOrderDays(t)
	exec(t, pool, `INSERT INTO lead_times (product_id, lead_days) VALUES (101, 2)`)
	addRun(t, pool, "2026-11-26", 3, "5") // 木。もう発注の日ではない
	addRun(t, pool, "2026-11-29", 2, "4") // 日。次に発注できる入庫は 12-04 なので、11-30〜12-03 の 4 日分。8 ＋ √16 ＝ 12
	want := []analytics.OrderDay{{Day: date("2026-11-29"), NextOrderDay: date("2026-12-02"), ReorderPoint: 12, ReorderLine: 6, SafetyStock: 4, StockWithOnOrder: 6}}
	if got := orderDays(t, pool); !reflect.DeepEqual(got, want) {
		t.Errorf("得た:\n%+v\n期待:\n%+v", got, want)
	}
}

// T-762: その日までのデータで作った回が無い発注の日と、95% 点の無い回の日は、返さない。次の発注の日は、そこに回が無くても変わらない
// （前の段を、伸ばさないため）
func TestStockTrendLeavesOutOrderDaysWithoutAForecast(t *testing.T) {
	pool := withOrderDays(t)
	addRun(t, pool, "2026-11-02", 1, "1") // 次の発注の日 11-05 には、回が無い
	addRun(t, pool, "2026-11-26", 3, "NULL")
	var days []string
	for _, day := range orderDays(t, pool) {
		days = append(days, day.Day.Format("01-02")+"→"+day.NextOrderDay.Format("01-02"))
	}
	if want := []string{"11-02→11-05", "11-30→12-03"}; !reflect.DeepEqual(days, want) {
		t.Errorf("発注の日 = %v、期待 %v", days, want)
	}
}
