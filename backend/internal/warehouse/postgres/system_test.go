package postgres_test

import (
	"context"
	"testing"
	"time"

	"storechat/internal/dbtest"
	"storechat/internal/seed"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/postgres"
)

// T-358: 元の DB の件数と合計とデータの期間は、システムの名前のスキーマの表から出す
func TestSystemTotalsAndSpansReadTheSystemSchemas(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	config := seed.Default()
	config.From = time.Date(2023, time.December, 30, 0, 0, 0, 0, time.UTC)
	config.To = time.Date(2024, time.February, 2, 0, 0, 0, 0, time.UTC)
	config.Members = 500
	data := seed.Generate(config)
	if err := seed.WriteDatabase(ctx, pool, data, warehouse.Systems); err != nil {
		t.Fatal(err)
	}

	table := func(name string) warehouse.Table {
		parsed, err := warehouse.ParseTable(name)
		if err != nil {
			t.Fatal(err)
		}
		return parsed
	}
	january, err := warehouse.ParseMonth("2024-01")
	if err != nil {
		t.Fatal(err)
	}

	var days, customers int64
	for _, day := range data.StoreDays {
		if day.Date.Year() == 2024 && day.Date.Month() == time.January {
			days++
			customers += int64(day.Customers)
		}
	}
	totals := postgres.NewSystemTotals(pool)
	month, err := totals.Totals(ctx, table("store_daily"), january)
	if err != nil {
		t.Fatal(err)
	}
	if month.Rows != days || month.Sums["customers"] != customers {
		t.Errorf("客数の 1 月: %+v（期待は %d 件、合計 %d）", month, days, customers)
	}
	stores, err := totals.Totals(ctx, table("stores"), warehouse.Month{})
	if err != nil || stores.Rows != int64(len(data.Stores)) {
		t.Errorf("店舗: %+v %v", stores, err)
	}

	first, last, found, err := postgres.NewSystemSource(pool).Span(ctx, table("sales_daily"))
	if err != nil || !found || first.String() != "2023-12" || last.String() != "2024-02" {
		t.Errorf("売上の期間: %s〜%s %v %v", first, last, found, err)
	}
}
