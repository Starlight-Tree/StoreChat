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

// T-249。データは e2e/fixture.sql に、4 つの表の、前の月の最後の日（8-31）・9 月の最初の日と最後の日・次の月の最初の日（10-01）の行を足したもの
func TestReadMonthWritesTheOtherMonthlyTablesAsCSVInTheFixedColumnOrder(t *testing.T) {
	pool := dbtest.WithFixture(t)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES
		  ('2026-10-01', 4, false, false);
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES
		  ('2026-08-31', 1, 101, 9, 9, false),
		  ('2026-09-30', 1, 102, 0, 6, true),
		  ('2026-09-01', 2, 101, 30, 12, false),
		  ('2026-09-01', 1, 101, 40, 20, false),
		  ('2026-10-01', 1, 101, 8, 8, false);
		INSERT INTO store_daily (day_date, store_id, customers) VALUES
		  ('2026-08-31', 1, 99),
		  ('2026-09-30', 1, 2),
		  ('2026-09-01', 2, 3),
		  ('2026-09-01', 1, 7),
		  ('2026-10-01', 1, 98);
		INSERT INTO hourly_sales (day_date, store_id, hour, sales_amount) VALUES
		  ('2026-08-31', 1, 8, 9000),
		  ('2026-09-30', 1, 12, 600),
		  ('2026-09-01', 2, 12, 1000),
		  ('2026-09-01', 1, 21, 500),
		  ('2026-09-01', 1, 8, 1500),
		  ('2026-10-01', 1, 8, 9000);
		INSERT INTO members (member_id, registered_on) VALUES
		  (1, '2026-01-01'),
		  (2, '2026-01-01');
		INSERT INTO member_visits (visit_id, member_id, day_date, store_id, amount) VALUES
		  (1, 1, '2026-08-31', 1, 900),
		  (2, 2, '2026-09-30', 1, 600),
		  (3, 1, '2026-09-01', 2, 1000),
		  (4, 1, '2026-09-01', 1, 800),
		  (5, 2, '2026-10-01', 1, 900)`)
	if err != nil {
		t.Fatal(err)
	}
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}

	// どの表も、見出しの行はない。9-01 と 9-30 は入る。前の月の 8-31 と、次の月の 10-01 は入らない。
	tables := []struct {
		name string
		want string
		rows int64
	}{
		// 列は、日・店舗・商品・期末在庫・入庫数・欠品。順は、日・店舗・商品
		{"inventory_daily", "2026-09-01,1,101,40,20,false\n" +
			"2026-09-01,2,101,30,12,false\n" +
			"2026-09-30,1,102,0,6,true\n", 3},
		// 列は、日・店舗・客数。順は、日・店舗
		{"store_daily", "2026-09-01,1,7\n" +
			"2026-09-01,2,3\n" +
			"2026-09-30,1,2\n", 3},
		// 列は、日・店舗・時間・売上。順は、日・店舗・時間
		{"hourly_sales", "2026-09-01,1,8,1500\n" +
			"2026-09-01,1,21,500\n" +
			"2026-09-01,2,12,1000\n" +
			"2026-09-30,1,12,600\n", 4},
		// 列は、来店 ID・会員・日・店舗・金額。順は、日・店舗・来店 ID
		{"member_visits", "4,1,2026-09-01,1,800\n" +
			"3,1,2026-09-01,2,1000\n" +
			"2,2,2026-09-30,1,600\n", 3},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			var csv bytes.Buffer
			rows, err := postgres.NewSource(pool).ReadMonth(context.Background(), warehouse.Table{Name: table.name}, month, &csv)
			if err != nil {
				t.Fatal(err)
			}
			if got := csv.String(); got != table.want {
				t.Errorf("CSV:\n%s\n期待:\n%s", got, table.want)
			}
			if rows != table.rows {
				t.Errorf("行数: %d（期待は %d）", rows, table.rows)
			}
		})
	}
}

// T-251。データは e2e/fixture.sql に、名前にカンマと引用符がある行（店舗 3・商品 103・カテゴリ 2）を足したもの
func TestReadAllWritesTheMasterTablesAsCSVWithoutSplittingByMonth(t *testing.T) {
	pool := dbtest.WithFixture(t)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO categories (category_id, category_name) VALUES (2, 'パン,"焼き立て"');
		INSERT INTO stores (store_id, store_name, region_id, location_type) VALUES (3, '新橋店, 北口', 1, 'suburb');
		INSERT INTO products (product_id, product_name, category_id, base_price) VALUES (103, '"特選" 牛乳,1L', 1, 250)`)
	if err != nil {
		t.Fatal(err)
	}

	// どの表も、全部の行を、ID の順に出す。見出しの行はない。カンマか引用符がある名前は、引用符で囲み、中の引用符は 2 つにする
	tables := []struct {
		name string
		want string
		rows int64
	}{
		// 列は、店舗 ID・店舗名・地域・駅前か郊外
		{"stores", "1,新宿店,1,station\n" +
			"2,渋谷店,1,station\n" +
			"3,\"新橋店, 北口\",1,suburb\n", 3},
		// 列は、商品 ID・商品名・カテゴリ・基準価格
		{"products", "101,牛乳 1L,1,200\n" +
			"102,緑茶 500ml,1,150\n" +
			"103,\"\"\"特選\"\" 牛乳,1L\",1,250\n", 3},
		// 列は、カテゴリ ID・カテゴリ名
		{"categories", "1,飲料\n" +
			"2,\"パン,\"\"焼き立て\"\"\"\n", 2},
	}
	for _, table := range tables {
		t.Run(table.name, func(t *testing.T) {
			var csv bytes.Buffer
			rows, err := postgres.NewSource(pool).ReadAll(context.Background(), warehouse.Table{Name: table.name}, &csv)
			if err != nil {
				t.Fatal(err)
			}
			if got := csv.String(); got != table.want {
				t.Errorf("CSV:\n%s\n期待:\n%s", got, table.want)
			}
			if rows != table.rows {
				t.Errorf("行数: %d（期待は %d）", rows, table.rows)
			}
		})
	}
}
