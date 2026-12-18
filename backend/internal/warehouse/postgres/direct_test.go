package postgres_test

import (
	"bytes"
	"context"
	"testing"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/postgres"
)

// T-256。データは e2e/fixture.sql に、売上がない店舗（3）、客数、次の月の最初の日（10-01）の売上を足したもの。
// 前の月の最後の日（8-31）の売上は、fixture にある
func TestDirectAggregatesStoreMonthSalesUnitsAndCustomers(t *testing.T) {
	pool := dbtest.WithFixture(t)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES
		  ('2026-10-01', 4, false, false);
		INSERT INTO stores (store_id, store_name, region_id, location_type) VALUES
		  (3, '新橋店', 1, 'suburb');
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES
		  ('2026-10-01', 1, 101, 1, 200, 200);
		INSERT INTO store_daily (day_date, store_id, customers) VALUES
		  ('2026-08-31', 1, 99),
		  ('2026-09-01', 1, 7),
		  ('2026-09-30', 1, 2),
		  ('2026-09-01', 2, 3),
		  ('2026-10-01', 1, 98)`)
	if err != nil {
		t.Fatal(err)
	}
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}

	// 列は、年月・店舗・売上・販売数・客数のあとに、在庫と会員の 10 列（T-267・T-268）。この月は在庫と会員のデータがないので、10 列とも 0。
	// 店舗 1 は 9-01 と 9-30 の合計（売上 2000 + 600、販売数 10 + 4、客数 7 + 2）。8-31 と 10-01 は入らない。
	// 店舗 3 は売上も客数もないが、0 で 1 行ある。順は、店舗の ID。見出しの行はない。
	const inventoryAndMembers = ",0,0,0,0,0,0,0,0,0,0"
	const want = "2026-09-01,1,2600,14,9" + inventoryAndMembers + "\n" +
		"2026-09-01,2,1000,5,3" + inventoryAndMembers + "\n" +
		"2026-09-01,3,0,0,0" + inventoryAndMembers + "\n"

	var csv bytes.Buffer
	rows, err := postgres.NewDirect(pool).Aggregate(context.Background(), warehouse.Aggregate{Name: "agg_store_month"}, month, &csv)
	if err != nil {
		t.Fatal(err)
	}
	if got := csv.String(); got != want {
		t.Errorf("CSV:\n%s\n期待:\n%s", got, want)
	}
	if rows != 3 {
		t.Errorf("行数: %d（期待は 3）", rows)
	}
}
