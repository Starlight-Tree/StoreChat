package analytics_test

import (
	"context"
	"errors"
	"testing"

	"storechat/internal/domain/analytics"

	adapter "storechat/internal/analytics"
	"storechat/internal/dbtest"
)

// T-59
func TestRankingReturnsTheBestAndWorstProductsInOrder(t *testing.T) {
	pool := dbtest.WithFixture(t)
	// 11 月の商品ごとの合計: 牛乳 2,400 / パン 1,000 / 緑茶 300 / 塩 100
	_, err := pool.Exec(context.Background(), `
		INSERT INTO products (product_id, product_name, category_id, base_price) VALUES (103, 'パン', 1, 100), (104, '塩', 1, 100);
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES
		  ('2026-11-30', 1, 103, 10, 100, 1000),
		  ('2026-11-30', 2, 104, 1, 100, 100);`)
	if err != nil {
		t.Fatal(err)
	}
	sales := adapter.NewSales(pool)

	// 期間を省くと、データの最終日の月
	ranking, err := sales.Rank(context.Background(), analytics.RankingQuery{N: 2})
	if err != nil {
		t.Fatal(err)
	}
	expectDates(t, ranking.From, ranking.To, "2026-11-01", "2026-11-30")
	expectProducts(t, "上位", ranking.Top, []analytics.RankedProduct{
		{ProductID: 101, ProductName: "牛乳 1L", SalesAmount: 2400},
		{ProductID: 103, ProductName: "パン", SalesAmount: 1000},
	})
	expectProducts(t, "下位", ranking.Bottom, []analytics.RankedProduct{
		{ProductID: 104, ProductName: "塩", SalesAmount: 100},
		{ProductID: 102, ProductName: "緑茶 500ml", SalesAmount: 300},
	})

	t.Run("件数の範囲の外は実行しない", func(t *testing.T) {
		for _, n := range []int{-1, 0, analytics.MaxRankingSize + 1} {
			if _, err := sales.Rank(context.Background(), analytics.RankingQuery{N: n}); !errors.Is(err, analytics.ErrInvalidQuery) {
				t.Errorf("N=%d: ErrInvalidQuery のはず: %v", n, err)
			}
		}
	})
}

func expectProducts(t *testing.T, name string, got, want []analytics.RankedProduct) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s の件数: %+v", name, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%s の %d 番目: %+v（期待は %+v）", name, i+1, got[i], want[i])
		}
	}
}
