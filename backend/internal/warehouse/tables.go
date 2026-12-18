package warehouse

import (
	"fmt"
	"strings"
)

// Tables は、写せる表。ここに足す表は、読む側（postgres）と載せる側（bigquery）の両方が、列の形を知っていること。
// 月ごとの表は、日付の列で月に区切って写す。Whole の表（一覧）は、毎回丸ごと写す。
var Tables = []Table{
	{Name: "sales_daily"},
	{Name: "inventory_daily"},
	{Name: "store_daily"},
	{Name: "hourly_sales"},
	{Name: "member_visits"},
	{Name: "stores", Whole: true},
	{Name: "products", Whole: true},
	{Name: "categories", Whole: true},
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
