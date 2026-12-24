package seed_test

import (
	"testing"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse"
)

// T-488: 元の DB に、在庫のシステムのスキーマで、発注と入荷までの日数が入る。入れ直しても、同じ行は書き換えない（docs/adr/0066-order-lead-time.md）
func TestWriteDatabaseWritesTheOrdersAndLeadTimes(t *testing.T) {
	pool := dbtest.New(t)
	data := short()
	writeDatabase(t, pool, warehouse.Systems)

	var units int64
	for _, row := range data.PurchaseOrders {
		units += int64(row.Units)
	}
	twoDays := 0
	for _, row := range data.LeadTimes {
		if row.Days == 2 {
			twoDays++
		}
	}
	if got := number(t, pool, "SELECT count(*) FROM inventory.purchase_orders"); got != int64(len(data.PurchaseOrders)) || got == 0 {
		t.Errorf("発注: %d 行（期待は %d）", got, len(data.PurchaseOrders))
	}
	if got := number(t, pool, "SELECT sum(units) FROM inventory.purchase_orders"); got != units {
		t.Errorf("発注の数の合計: %d（期待は %d）", got, units)
	}
	if got := number(t, pool, "SELECT count(*) FROM inventory.lead_times"); got != int64(len(data.LeadTimes)) || got == 0 {
		t.Errorf("入荷までの日数: %d 行（期待は %d）", got, len(data.LeadTimes))
	}
	if got := number(t, pool, "SELECT count(*) FROM inventory.lead_times WHERE lead_days = 2"); got != int64(twoDays) || got == 0 {
		t.Errorf("入荷まで 2 日の商品: %d（期待は %d）", got, twoDays)
	}

	version := func() int64 {
		return number(t, pool, "SELECT (SELECT sum(xmin::text::bigint) FROM inventory.purchase_orders) + (SELECT sum(xmin::text::bigint) FROM inventory.lead_times)")
	}
	before := version()
	writeDatabase(t, pool, warehouse.Systems)
	if after := version(); after != before {
		t.Errorf("同じデータなのに、行が書き換わりました: %d → %d", before, after)
	}
}
