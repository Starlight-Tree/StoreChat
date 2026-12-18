package postgres_test

import (
	"bytes"
	"context"
	"testing"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/postgres"
)

// T-268。データは e2e/fixture.sql（9 月の売上は店舗 1 が 2600・14 個、店舗 2 が 1000・5 個）に、売上がない店舗（3）と会員の来店を足したもの。
// 前の月の最後の日（8-31）と次の月の最初の日（10-01）の来店は、数えない
func TestDirectAggregatesStoreMonthMemberVisits(t *testing.T) {
	pool := dbtest.WithFixture(t)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES
		  ('2026-10-01', 4, false, false);
		INSERT INTO stores (store_id, store_name, region_id, location_type) VALUES
		  (3, '新橋店', 1, 'suburb');
		INSERT INTO members (member_id, registered_on) VALUES
		  (1, '2026-01-01'),
		  (2, '2026-01-01');
		INSERT INTO member_visits (visit_id, member_id, day_date, store_id, amount) VALUES
		  (1, 1, '2026-08-31', 1, 900),
		  (2, 1, '2026-09-01', 1, 800),
		  (3, 1, '2026-09-30', 1, 700),
		  (4, 2, '2026-09-30', 1, 600),
		  (5, 1, '2026-09-01', 2, 1000),
		  (6, 2, '2026-10-01', 1, 500)`)
	if err != nil {
		t.Fatal(err)
	}
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}

	// 会員の列は、来店の回数・来た会員・2 回以上来た会員・購入額の順。在庫の列は、この月の在庫がないので 0。
	// 店舗 1: 会員 1 が 2 回（800・700）、会員 2 が 1 回（600）。来店 3 回、来た会員 2 人（同じ人は 1 人）、2 回以上来た会員 1 人、購入額 2100。
	// 店舗 2: 会員 1 が 1 回（1000）。同じ会員 1 が、店舗 1 にも来ているが、店舗ごとに数える。
	// 店舗 3: 来店がないので、どれも 0。
	const inventory = ",0,0,0,0,0,0"
	const want = "2026-09-01,1,2600,14,0" + inventory + ",3,2,1,2100\n" +
		"2026-09-01,2,1000,5,0" + inventory + ",1,1,0,1000\n" +
		"2026-09-01,3,0,0,0" + inventory + ",0,0,0,0\n"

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
