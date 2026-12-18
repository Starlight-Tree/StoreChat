package postgres_test

import (
	"bytes"
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/postgres"
)

func readMonth(t *testing.T, pool *pgxpool.Pool, text string) (string, int64) {
	t.Helper()
	month, err := warehouse.ParseMonth(text)
	if err != nil {
		t.Fatal(err)
	}
	var csv bytes.Buffer
	rows, err := postgres.NewSource(pool).ReadMonth(context.Background(), warehouse.Table{Name: "sales_daily"}, month, &csv)
	if err != nil {
		t.Fatal(err)
	}
	return csv.String(), rows
}

// T-234。データは e2e/fixture.sql に、販促ありの行（9-15）と、次の月の最初の日の行（10-01）を足したもの
func TestReadMonthWritesSalesAsCSVInTheFixedColumnOrder(t *testing.T) {
	pool := dbtest.WithFixture(t)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES
		  ('2026-09-15', 2, false, false),
		  ('2026-10-01', 4, false, false);
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount, on_promotion) VALUES
		  ('2026-09-15', 2, 102, 2, 150, 300, true),
		  ('2026-10-01', 1, 101, 1, 200, 200, false)`)
	if err != nil {
		t.Fatal(err)
	}

	// 列は、日・店舗・商品・個数・単価・売上・販促。順は、日・店舗・商品。見出しの行はない。
	// 9-01 と 9-30 は入る。前の月の 8-31 と、次の月の 10-01 は入らない。
	const want = "2026-09-01,1,101,10,200,2000,false\n" +
		"2026-09-01,2,101,5,200,1000,false\n" +
		"2026-09-15,2,102,2,150,300,true\n" +
		"2026-09-30,1,102,4,150,600,false\n"

	got, rows := readMonth(t, pool, "2026-09")
	if got != want {
		t.Errorf("CSV:\n%s\n期待:\n%s", got, want)
	}
	if rows != 4 {
		t.Errorf("行数: %d（期待は 4）", rows)
	}
}

// T-235。データは e2e/fixture.sql（7 月の売上はない）
func TestReadMonthWithoutSalesIsZeroRowsNotAnError(t *testing.T) {
	got, rows := readMonth(t, dbtest.WithFixture(t), "2026-07")
	if got != "" || rows != 0 {
		t.Errorf("CSV %q、行数 %d（期待は空と 0）", got, rows)
	}
}
