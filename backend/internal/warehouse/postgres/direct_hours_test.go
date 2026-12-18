package postgres_test

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"testing"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/postgres"
)

// T-270。データは e2e/fixture.sql に、売上がない店舗（3）と、時間帯別の売上を足したもの。
// 前の月の最後の日（8-31）と次の月の最初の日（10-01）の売上は、数えない
func TestDirectAggregatesStoreHourMonth(t *testing.T) {
	pool := dbtest.WithFixture(t)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES
		  ('2026-10-01', 4, false, false);
		INSERT INTO stores (store_id, store_name, region_id, location_type) VALUES
		  (3, '新橋店', 1, 'suburb');
		INSERT INTO hourly_sales (day_date, store_id, hour, sales_amount) VALUES
		  ('2026-08-31', 1, 8, 9000),
		  ('2026-09-01', 1, 8, 1500),
		  ('2026-09-01', 1, 21, 500),
		  ('2026-09-01', 2, 12, 1000),
		  ('2026-09-30', 1, 12, 600),
		  ('2026-10-01', 1, 8, 9000)`)
	if err != nil {
		t.Fatal(err)
	}
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}

	// 店舗 × 時間（8〜21 の 14 時間）の全部の行がある。売上がない時間帯は 0。順は、店舗・時間
	sales := map[[2]int]int{{1, 8}: 1500, {1, 12}: 600, {1, 21}: 500, {2, 12}: 1000}
	var want strings.Builder
	for store := 1; store <= 3; store++ {
		for hour := 8; hour <= 21; hour++ {
			fmt.Fprintf(&want, "2026-09-01,%d,%d,%d\n", store, hour, sales[[2]int{store, hour}])
		}
	}

	var csv bytes.Buffer
	rows, err := postgres.NewDirect(pool).Aggregate(context.Background(), warehouse.Aggregate{Name: "agg_store_hour_month"}, month, &csv)
	if err != nil {
		t.Fatal(err)
	}
	if got := csv.String(); got != want.String() {
		t.Errorf("CSV:\n%s\n期待:\n%s", got, want.String())
	}
	if rows != 42 {
		t.Errorf("行数: %d（期待は 3 店舗 × 14 時間 = 42）", rows)
	}
}
