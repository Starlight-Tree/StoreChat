package analytics_test

import (
	"testing"

	"storechat/internal/domain/analytics"

	salesdb "storechat/internal/analytics"
	"storechat/internal/dbtest"
)

// T-55
func TestSalesByHourAddUpToTheDaysSales(t *testing.T) {
	pool := dbtest.WithFixture(t)
	// 11/30 の売上は 2,700（新宿店 900・渋谷店 1,800）。時間帯別も同じ合計にする
	exec(t, pool, `INSERT INTO hourly_sales (day_date, store_id, hour, sales_amount) VALUES
		('2026-11-30', 1, 10, 400), ('2026-11-30', 1, 18, 500),
		('2026-11-30', 2, 10, 800), ('2026-11-30', 2, 18, 1000);`)
	sales := salesdb.NewSales(pool)
	thatDay := func(groupBy ...analytics.Dimension) analytics.Query {
		return analytics.Query{GroupBy: groupBy, From: day("2026-11-30"), To: day("2026-11-30")}
	}

	byHour := total(t, sales, thatDay(analytics.Hour))
	expectRows(t, byHour.Rows, []analytics.Row{
		{Hour: 10, SalesAmount: 1200},
		{Hour: 18, SalesAmount: 1500},
	})

	var sum int64
	for _, row := range byHour.Rows {
		sum += row.SalesAmount
	}
	var daily int64
	for _, row := range total(t, sales, thatDay(analytics.Store)).Rows {
		daily += row.SalesAmount
	}
	if sum != daily {
		t.Errorf("時間帯の合計 %d が、その日の売上 %d と違います", sum, daily)
	}

	byStoreAndHour := total(t, sales, thatDay(analytics.Store, analytics.Hour))
	expectRows(t, byStoreAndHour.Rows, []analytics.Row{
		{StoreID: 1, StoreName: "新宿店", Hour: 10, SalesAmount: 400},
		{StoreID: 1, StoreName: "新宿店", Hour: 18, SalesAmount: 500},
		{StoreID: 2, StoreName: "渋谷店", Hour: 10, SalesAmount: 800},
		{StoreID: 2, StoreName: "渋谷店", Hour: 18, SalesAmount: 1000},
	})
}
