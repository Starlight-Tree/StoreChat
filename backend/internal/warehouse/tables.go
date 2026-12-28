package warehouse

import (
	"fmt"
	"strings"
)

// Tables は、写せる表。ここに足す表は、読む側（postgres）と載せる側（bigquery）の両方が、列の形を知っていること。
// 月ごとの表は、日付の列で月に区切って写す。Whole の表（一覧）は、毎回丸ごと写す。
// System は、その表を出すシステム（docs/adr/0046-source-systems.md）。
var Tables = []Table{
	{Name: "sales_daily", System: SystemPOS},
	{Name: "inventory_daily", System: SystemInventory},
	{Name: "purchase_orders", System: SystemInventory}, // 発注。day_date が発注日（docs/adr/0066-order-lead-time.md）
	{Name: "store_daily", System: SystemPOS},
	{Name: "hourly_sales", System: SystemPOS},
	{Name: "member_visits", System: SystemMembers},
	{Name: "weather_daily", System: SystemWeather},
	{Name: "stores", Whole: true, System: SystemPOS},
	{Name: "products", Whole: true, System: SystemPOS},
	{Name: "categories", Whole: true, System: SystemPOS},
	{Name: "regions", Whole: true, System: SystemPOS},
	{Name: "members", Whole: true, System: SystemMembers},
	// 店舗とカテゴリを指すので、一覧の最後に置く（配る順は、この並び）
	{Name: "delivery_schedules", Whole: true, System: SystemInventory},
	{Name: "lead_times", Whole: true, System: SystemInventory}, // 商品を指す
	// 行事の日と、行事の商品（商品を指す。docs/adr/0079-event-order-deadline.md）
	{Name: "event_dates", Whole: true, System: SystemInventory},
	{Name: "event_products", Whole: true, System: SystemInventory},
}

// sumColumns は、表ごとの、送り状に合計を書く列。一覧の表は、件数だけ。
var sumColumns = map[string][]string{
	"sales_daily":     {"units", "sales_amount"},
	"hourly_sales":    {"sales_amount"},
	"store_daily":     {"customers"},
	"inventory_daily": {"stock_end", "received"},
	"purchase_orders": {"units"},
	"member_visits":   {"amount"},
	"weather_daily":   {"mean_temp_tenths", "normal_temp_tenths"},
}

// Sums は、送り状に合計を書く列。
func (t Table) Sums() []string { return sumColumns[t.Name] }

// Dataset は、表の明細を置く、BigQuery のデータセット。システムごとに分ける。
func (t Table) Dataset() string { return "storechat_raw_" + string(t.System) }

// File は、置き場のデータのファイルの名前。一覧の表は、月にかかわらず all.csv。
func (t Table) File(month Month) string {
	if t.Whole {
		month = Month{}
	}
	return FileName(t.System, t.Name, month)
}

// ParseTable は、名前から、写せる表を返す。知らない名前は断り、写せる表を伝える。
func ParseTable(name string) (Table, error) {
	for _, table := range Tables {
		if table.Name == name {
			return table, nil
		}
	}
	names := make([]string, len(Tables))
	for i, table := range Tables {
		names[i] = table.Name
	}
	return Table{}, fmt.Errorf("知らない表です: %q（写せる表: %s）", name, strings.Join(names, ", "))
}
