package postgres_test

import (
	"bytes"
	"context"
	"testing"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/postgres"
)

// T-267。データは e2e/fixture.sql（9 月の売上は店舗 1 が 2600・14 個、店舗 2 が 1000・5 個）に、売上がない店舗（3）と在庫を足したもの。
// 前の月の最後の日（8-31）と次の月の最初の日（10-01）の在庫は、数えない
func TestDirectAggregatesStoreMonthInventory(t *testing.T) {
	pool := dbtest.WithFixture(t)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES
		  ('2026-09-02', 3, false, false),
		  ('2026-09-15', 2, false, false),
		  ('2026-10-01', 4, false, false);
		INSERT INTO stores (store_id, store_name, region_id, location_type) VALUES
		  (3, '新橋店', 1, 'suburb');
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES
		  ('2026-08-31', 1, 101, 9, 9, true),
		  ('2026-09-01', 1, 101, 40, 20, false),
		  ('2026-09-01', 1, 102, 10, 5, false),
		  ('2026-09-02', 1, 101, 30, 0, false),
		  ('2026-09-02', 1, 102, 0, 0, true),
		  ('2026-09-30', 1, 101, 20, 0, false),
		  ('2026-09-01', 2, 101, 30, 12, false),
		  ('2026-09-15', 2, 101, 0, 0, true),
		  ('2026-10-01', 1, 101, 8, 8, true)`)
	if err != nil {
		t.Fatal(err)
	}
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}

	// 在庫の列は、月末の在庫・入荷・欠品した「商品 × 日」・全部の「商品 × 日」・日ごとの在庫の合計・在庫の記録がある日数の順。
	// 店舗 1: 月末の在庫は、記録がある最後の日（9-30）の 20。入荷は 20 + 5。欠品は 9-02 の 1 つ、全部で 5 つ。
	//   在庫の合計は 40 + 10 + 30 + 0 + 20 = 100。記録がある日は 9-01・9-02・9-30 の 3 日。
	// 店舗 2: 月末の在庫は、最後の日（9-15）の 0。入荷は 12。欠品 1 つ、全部で 2 つ。在庫の合計は 30。2 日。
	// 店舗 3: 在庫の記録がないので、どれも 0。会員の列は、この月の来店がないので 0。
	const members = ",0,0,0,0"
	const want = "2026-09-01,1,2600,14,0,20,25,1,5,100,3" + members + "\n" +
		"2026-09-01,2,1000,5,0,0,12,1,2,30,2" + members + "\n" +
		"2026-09-01,3,0,0,0,0,0,0,0,0,0" + members + "\n"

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
