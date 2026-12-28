package warehouse_test

import (
	"slices"
	"testing"

	"storechat/internal/warehouse"
)

// T-312: 写せる表は、システムを持つ。会員と地域の一覧が加わる。
// 表から、置き場のファイルの名前と、明細のデータセットが決まる
func TestTablesBelongToSystems(t *testing.T) {
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		system        warehouse.System
		dataset, file string
		sums          []string
	}{
		"sales_daily":        {warehouse.SystemPOS, "storechat_raw_pos", "pos/sales_daily/2026-09.csv", []string{"units", "sales_amount"}},
		"hourly_sales":       {warehouse.SystemPOS, "storechat_raw_pos", "pos/hourly_sales/2026-09.csv", []string{"sales_amount"}},
		"store_daily":        {warehouse.SystemPOS, "storechat_raw_pos", "pos/store_daily/2026-09.csv", []string{"customers"}},
		"stores":             {warehouse.SystemPOS, "storechat_raw_pos", "pos/stores/all.csv", nil},
		"products":           {warehouse.SystemPOS, "storechat_raw_pos", "pos/products/all.csv", nil},
		"categories":         {warehouse.SystemPOS, "storechat_raw_pos", "pos/categories/all.csv", nil},
		"regions":            {warehouse.SystemPOS, "storechat_raw_pos", "pos/regions/all.csv", nil},
		"inventory_daily":    {warehouse.SystemInventory, "storechat_raw_inventory", "inventory/inventory_daily/2026-09.csv", []string{"stock_end", "received"}},
		"member_visits":      {warehouse.SystemMembers, "storechat_raw_members", "members/member_visits/2026-09.csv", []string{"amount"}},
		"members":            {warehouse.SystemMembers, "storechat_raw_members", "members/members/all.csv", nil},
		"delivery_schedules": {warehouse.SystemInventory, "storechat_raw_inventory", "inventory/delivery_schedules/all.csv", nil},
		"purchase_orders":    {warehouse.SystemInventory, "storechat_raw_inventory", "inventory/purchase_orders/2026-09.csv", []string{"units"}},
		"lead_times":         {warehouse.SystemInventory, "storechat_raw_inventory", "inventory/lead_times/all.csv", nil},
		"event_dates":        {warehouse.SystemInventory, "storechat_raw_inventory", "inventory/event_dates/all.csv", nil},
		"event_products":     {warehouse.SystemInventory, "storechat_raw_inventory", "inventory/event_products/all.csv", nil},
		"weather_daily":      {warehouse.SystemWeather, "storechat_raw_weather", "weather/weather_daily/2026-09.csv", []string{"mean_temp_tenths", "normal_temp_tenths"}},
	}
	if len(warehouse.Tables) != len(want) {
		t.Errorf("写せる表: %d 個（欲しいのは %d 個）", len(warehouse.Tables), len(want))
	}
	for name, w := range want {
		table, err := warehouse.ParseTable(name)
		if err != nil {
			t.Error(err)
			continue
		}
		if table.System != w.system || table.Dataset() != w.dataset || table.File(month) != w.file || !slices.Equal(table.Sums(), w.sums) {
			t.Errorf("%s: システム %q、データセット %q、ファイル %q、合計の列 %v", name, table.System, table.Dataset(), table.File(month), table.Sums())
		}
	}
}
