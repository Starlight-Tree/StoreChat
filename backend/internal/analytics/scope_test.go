package analytics_test

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"storechat/internal/domain/analytics"

	salesdb "storechat/internal/analytics"
	"storechat/internal/domain/access"
)

// T-104
func TestStoreManagerSeesOnlyTheirStore(t *testing.T) {
	pool := withStock(t)
	exec(t, pool, `
		INSERT INTO store_daily (day_date, store_id, customers) VALUES ('2026-11-30', 1, 3), ('2026-11-30', 2, 4);
		INSERT INTO hourly_sales (day_date, store_id, hour, sales_amount) VALUES ('2026-11-30', 1, 9, 100), ('2026-11-30', 2, 9, 200);`)
	sales := salesdb.NewSales(pool)
	// 新宿店の店長
	ctx := access.Limit(context.Background(), access.Store{ID: 1, Name: "新宿店"})

	// 11 月の新宿店は、牛乳 600・緑茶 300。前の月は、牛乳 1,400 だけ（緑茶が売れたのは渋谷店）
	total, err := sales.Total(ctx, analytics.Query{GroupBy: []analytics.Dimension{analytics.Product}, Compare: analytics.PreviousMonth})
	if err != nil {
		t.Fatal(err)
	}
	if len(total.Rows) != 2 || total.Rows[0].SalesAmount != 600 || total.Rows[1].SalesAmount != 300 {
		t.Fatalf("商品別の売上: %+v", total.Rows)
	}
	if before := total.Rows[0].CompareAmount; before == nil || *before != 1400 {
		t.Errorf("牛乳の前の月: %v", before)
	}
	if before := total.Rows[1].CompareAmount; before != nil {
		t.Errorf("緑茶の前の月は、渋谷店の分を入れないので空のはず: %v", *before)
	}

	hourly, err := sales.Total(ctx, analytics.Query{GroupBy: []analytics.Dimension{analytics.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	if len(hourly.Rows) != 1 || hourly.Rows[0].SalesAmount != 100 {
		t.Errorf("時間帯別の売上: %+v", hourly.Rows)
	}

	ranking, err := sales.Rank(ctx, analytics.RankingQuery{N: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(ranking.Top) != 2 || ranking.Top[0].SalesAmount != 600 || ranking.Bottom[0].SalesAmount != 300 {
		t.Errorf("順位: %+v", ranking)
	}

	inventory, err := sales.Inventory(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory.Rows) != 1 || inventory.Rows[0].StoreName != "新宿店" {
		t.Errorf("在庫: %+v", inventory.Rows)
	}

	// 渋谷店の牛乳の欠品は、数えない
	stockouts, err := sales.Stockouts(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := []analytics.ProductStockout{
		{ProductID: 101, ProductName: "牛乳 1L", Days: 1},
		{ProductID: 102, ProductName: "緑茶 500ml", Days: 1},
	}
	if !reflect.DeepEqual(stockouts.Rows, want) {
		t.Errorf("欠品: %+v", stockouts.Rows)
	}

	spend, err := sales.Spend(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(spend.Rows) != 1 || spend.Rows[0].StoreName != "新宿店" || spend.Rows[0].SalesAmount != 900 {
		t.Errorf("客単価: %+v", spend.Rows)
	}

	// 地域のリピート率は、ほかの店舗の客も数えるので、出さない
	if _, err := sales.Repeat(ctx, nil); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("リピート率は断るはず: %v", err)
	}
}
