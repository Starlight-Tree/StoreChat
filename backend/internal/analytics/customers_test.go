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

// T-63
func TestDividingByZeroLeavesTheValueEmpty(t *testing.T) {
	pool := dbtest.WithFixture(t)
	// 新宿店は在庫なし・客数 0（売上はある）。空の店は、売上も在庫もない
	exec(t, pool, `
		INSERT INTO stores (store_id, store_name, region_id, location_type) VALUES (3, '空の店', 1, 'suburb');
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES ('2026-11-30', 3, 101, 0, 200, 0);
		INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES
		  ('2026-11-30', 1, 101, 0, 0, true),
		  ('2026-11-30', 3, 101, 0, 0, true);
		INSERT INTO store_daily (day_date, store_id, customers) VALUES ('2026-11-30', 1, 0);`)
	sales := analytics.NewSales(pool)

	inventory, err := sales.Inventory(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(inventory.Rows) != 2 {
		t.Fatalf("在庫の行の数: %d", len(inventory.Rows))
	}
	if inventory.Rows[0].Turnover != nil {
		t.Errorf("在庫がない店の回転率は空のはず: %v", *inventory.Rows[0].Turnover)
	}
	expectValue(t, "在庫がなくなった店の販売率", inventory.Rows[0].SellThrough, 1)
	if empty := inventory.Rows[1]; empty.Turnover != nil || empty.SellThrough != nil {
		t.Errorf("売上も在庫もない店は、どちらも空のはず: %+v", empty)
	}

	spend, err := sales.Spend(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(spend.Rows) != 1 || spend.Rows[0].AvgSpend != nil {
		t.Errorf("客数 0 の客単価は空のはず: %+v", spend.Rows)
	}
}
