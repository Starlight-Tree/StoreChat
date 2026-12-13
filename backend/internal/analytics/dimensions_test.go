package analytics_test

import (
	"testing"

	"storechat/internal/domain/analytics"

	salesdb "storechat/internal/analytics"
	"storechat/internal/dbtest"
)

// T-54（地域・カテゴリ）
func TestSalesByRegionAndCategory(t *testing.T) {
	pool := dbtest.WithFixture(t)
	// 11 月は、関東の飲料が 2,700。関西の食品を 500 足す
	exec(t, pool, `
		INSERT INTO regions (region_id, region_name) VALUES (2, '関西');
		INSERT INTO categories (category_id, category_name) VALUES (2, '食品');
		INSERT INTO stores (store_id, store_name, region_id, location_type) VALUES (3, '梅田店', 2, 'station');
		INSERT INTO products (product_id, product_name, category_id, base_price) VALUES (103, 'パン', 2, 100);
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES ('2026-11-30', 3, 103, 5, 100, 500);`)
	sales := salesdb.NewSales(pool)
	november := func(groupBy ...analytics.Dimension) analytics.Query {
		return analytics.Query{GroupBy: groupBy, From: day("2026-11-01"), To: day("2026-11-30")}
	}

	expectRows(t, total(t, sales, november(analytics.Region)).Rows, []analytics.Row{
		{RegionID: 1, RegionName: "関東", SalesAmount: 2700},
		{RegionID: 2, RegionName: "関西", SalesAmount: 500},
	})
	expectRows(t, total(t, sales, november(analytics.Category)).Rows, []analytics.Row{
		{CategoryID: 1, CategoryName: "飲料", SalesAmount: 2700},
		{CategoryID: 2, CategoryName: "食品", SalesAmount: 500},
	})
	expectRows(t, total(t, sales, november(analytics.Region, analytics.Store, analytics.Category)).Rows, []analytics.Row{
		{RegionID: 1, RegionName: "関東", StoreID: 1, StoreName: "新宿店", CategoryID: 1, CategoryName: "飲料", SalesAmount: 900},
		{RegionID: 1, RegionName: "関東", StoreID: 2, StoreName: "渋谷店", CategoryID: 1, CategoryName: "飲料", SalesAmount: 1800},
		{RegionID: 2, RegionName: "関西", StoreID: 3, StoreName: "梅田店", CategoryID: 2, CategoryName: "食品", SalesAmount: 500},
	})
}

// T-54（商品）
func TestSalesByProduct(t *testing.T) {
	sales := salesdb.NewSales(dbtest.WithFixture(t))
	november := func(groupBy ...analytics.Dimension) analytics.Query {
		return analytics.Query{GroupBy: groupBy, From: day("2026-11-01"), To: day("2026-11-30")}
	}

	expectRows(t, total(t, sales, november(analytics.Product)).Rows, []analytics.Row{
		{ProductID: 101, ProductName: "牛乳 1L", SalesAmount: 2400},
		{ProductID: 102, ProductName: "緑茶 500ml", SalesAmount: 300},
	})
	expectRows(t, total(t, sales, november(analytics.Store, analytics.Product)).Rows, []analytics.Row{
		{StoreID: 1, StoreName: "新宿店", ProductID: 101, ProductName: "牛乳 1L", SalesAmount: 600},
		{StoreID: 1, StoreName: "新宿店", ProductID: 102, ProductName: "緑茶 500ml", SalesAmount: 300},
		{StoreID: 2, StoreName: "渋谷店", ProductID: 101, ProductName: "牛乳 1L", SalesAmount: 1800},
	})
}
