package analytics_test

import (
	"context"
	"testing"

	"storechat/internal/analytics"
	"storechat/internal/dbtest"
)

// T-64
func TestAverageSpendIsSalesDividedByCustomers(t *testing.T) {
	pool := dbtest.WithFixture(t)
	// 11 月の売上は、新宿店 900・渋谷店 1,800
	exec(t, pool, `INSERT INTO store_daily (day_date, store_id, customers) VALUES ('2026-11-30', 1, 3), ('2026-11-30', 2, 4);`)

	report, err := analytics.NewSales(pool).Spend(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	expectMonth(t, report.Month, "2026-11")
	if len(report.Rows) != 2 {
		t.Fatalf("行の数: %d", len(report.Rows))
	}
	shinjuku, shibuya := report.Rows[0], report.Rows[1]
	if shinjuku.StoreName != "新宿店" || shinjuku.Customers != 3 || shinjuku.SalesAmount != 900 {
		t.Errorf("新宿店: %+v", shinjuku)
	}
	expectValue(t, "新宿店の客単価", shinjuku.AvgSpend, 300)
	expectValue(t, "渋谷店の客単価", shibuya.AvgSpend, 450)
}
