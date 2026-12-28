package postgres_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/postgres"
)

// withProductSales は、e2e/fixture.sql（9 月の売上は、商品 101 が 3000・15 個、商品 102 が 600・4 個）に、商品・売上・在庫を足した DB を作る。
// 9 月の商品ごとの売上: 101 が 3000、103 が 900、102 が 600、104 と 105 が 200、106 が 100（合計 5000）。
// 前の月の最後の日（8-31）と次の月の最初の日（10-01）の行は、数えない
func withProductSales(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := dbtest.WithFixture(t)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES
		  ('2026-09-02', 3, false, false),
		  ('2026-10-01', 4, false, false);
		INSERT INTO stores (store_id, store_name, region_id, location_type) VALUES
		  (3, '新橋店', 1, 'suburb');
		INSERT INTO products (product_id, product_name, category_id, base_price) VALUES
		  (103, '牛乳 2L', 1, 300),
		  (104, 'お茶 2L', 1, 100),
		  (105, '水 500ml', 1, 100),
		  (106, '炭酸水', 1, 100);
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES
		  ('2026-09-01', 1, 103, 3, 300, 900),
		  ('2026-09-01', 2, 104, 2, 100, 200),
		  ('2026-09-01', 1, 105, 2, 100, 200),
		  ('2026-09-30', 2, 106, 1, 100, 100),
		  ('2026-10-01', 1, 106, 50, 100, 5000);
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES
		  ('2026-08-31', 1, 101, 9, 9, true),
		  ('2026-09-01', 1, 101, 40, 20, false),
		  ('2026-09-02', 1, 101, 0, 0, true),
		  ('2026-09-01', 2, 101, 30, 12, false),
		  ('2026-09-01', 1, 102, 10, 5, false),
		  ('2026-10-01', 1, 102, 8, 8, true)`)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

func directSeptember(t *testing.T, pool *pgxpool.Pool, name string) (string, int64) {
	t.Helper()
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	var csv bytes.Buffer
	rows, err := postgres.NewDirect(pool).Aggregate(context.Background(), warehouse.Aggregate{Name: name}, month, &csv)
	if err != nil {
		t.Fatal(err)
	}
	return csv.String(), rows
}

// T-269: 商品 × 月。列は、年月・商品・売上・販売数・欠品の日数・全部の「店舗 × 日」・売上の順位・売上の累計・ABC のランク。
// 順位は売上の大きい順で、同じ売上は商品 ID の小さい順（104 と 105）。累計が全体（5000）の 70% 以下は A、90% 以下は B、残りは C。
// 102 は、累計 4500 がちょうど 90% なので B。商品は全部の行がある（売上がなくても 1 行）。
// 欠品は、在庫の記録のうち欠品した行の数（商品 101 は、3 行のうち 9-02 の 1 行）
func TestDirectAggregatesProductMonthWithRankAndABC(t *testing.T) {
	const want = "2026-09-01,101,3000,15,1,3,1,3000,A\n" +
		"2026-09-01,102,600,4,0,1,3,4500,B\n" +
		"2026-09-01,103,900,3,0,0,2,3900,B\n" +
		"2026-09-01,104,200,2,0,0,4,4700,C\n" +
		"2026-09-01,105,200,2,0,0,5,4900,C\n" +
		"2026-09-01,106,100,1,0,0,6,5000,C\n"

	got, rows := directSeptember(t, withProductSales(t), "agg_product_month")

	if got != want {
		t.Errorf("CSV:\n%s\n期待:\n%s", got, want)
	}
	if rows != 6 {
		t.Errorf("行数: %d（期待は 6）", rows)
	}
}

// T-269: 店舗 × 商品 × 月。順位・累計・ABC は、店舗の中で付ける。売上がない店舗・商品は、売上 0・ランク C
// （店舗 1 の合計は 3700。累計 2000 は 54% で A、2900 は 78% で B、3500 は 95% で C）。
// 店舗 2 の合計は 1300 で、商品 101 は 1000 で 77% なので B。店舗 3 は売上がなく、順位は商品 ID の順
func TestDirectAggregatesStoreProductMonthWithRankAndABCInsideTheStore(t *testing.T) {
	const want = "2026-09-01,1,101,2000,10,1,2,1,2000,A\n" +
		"2026-09-01,1,102,600,4,0,1,3,3500,C\n" +
		"2026-09-01,1,103,900,3,0,0,2,2900,B\n" +
		"2026-09-01,1,104,0,0,0,0,5,3700,C\n" +
		"2026-09-01,1,105,200,2,0,0,4,3700,C\n" +
		"2026-09-01,1,106,0,0,0,0,6,3700,C\n" +
		"2026-09-01,2,101,1000,5,0,1,1,1000,B\n" +
		"2026-09-01,2,102,0,0,0,0,4,1300,C\n" +
		"2026-09-01,2,103,0,0,0,0,5,1300,C\n" +
		"2026-09-01,2,104,200,2,0,0,2,1200,C\n" +
		"2026-09-01,2,105,0,0,0,0,6,1300,C\n" +
		"2026-09-01,2,106,100,1,0,0,3,1300,C\n" +
		"2026-09-01,3,101,0,0,0,0,1,0,C\n" +
		"2026-09-01,3,102,0,0,0,0,2,0,C\n" +
		"2026-09-01,3,103,0,0,0,0,3,0,C\n" +
		"2026-09-01,3,104,0,0,0,0,4,0,C\n" +
		"2026-09-01,3,105,0,0,0,0,5,0,C\n" +
		"2026-09-01,3,106,0,0,0,0,6,0,C\n"

	got, rows := directSeptember(t, withProductSales(t), "agg_store_product_month")

	if got != want {
		t.Errorf("CSV:\n%s\n期待:\n%s", got, want)
	}
	if rows != 18 {
		t.Errorf("行数: %d（期待は 3 店舗 × 6 商品 = 18）", rows)
	}
}

// T-636: 行事の時期だけ扱う商品は、その月に扱っていなければ、集計の行を作らない（死に筋と ABC に、季節外の商品を並べない。
// docs/adr/0079-event-order-deadline.md）。店舗ごとの集計は、扱った店舗だけ。ほかの商品は、売上がなくても 1 行ある（T-269）
func TestDirectLeavesOutEventProductsThatWereNotOnSale(t *testing.T) {
	pool := withProductSales(t)
	// 106 は 9 月に店舗 2 で売れた。107 は 8 月にだけ売れた
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO products (product_id, product_name, category_id, base_price) VALUES (107, 'うなぎのかば焼き', 1, 1280);
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES ('2026-08-31', 1, 107, 1, 1280, 1280);
		INSERT INTO event_products (product_id, event_id, sells_before, sells_after) VALUES (106, 1, 14, 1), (107, 2, 14, 1)`); err != nil {
		t.Fatal(err)
	}
	products, rows := directSeptember(t, pool, "agg_product_month")
	if rows != 6 || !strings.Contains(products, ",106,100,1,") || strings.Contains(products, ",107,") {
		t.Errorf("商品 × 月: %d 行（101〜106 の 6 行のはず）\n%s", rows, products)
	}
	stores, rows := directSeptember(t, pool, "agg_store_product_month")
	if rows != 16 || !strings.Contains(stores, ",2,106,100,1,") || strings.Contains(stores, ",1,106,") || strings.Contains(stores, ",107,") {
		t.Errorf("店舗 × 商品 × 月: %d 行（3 店舗 × 5 商品 ＋ 店舗 2 の 106 の 16 行のはず）\n%s", rows, stores)
	}
}
