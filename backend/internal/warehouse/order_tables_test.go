package warehouse_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"storechat/internal/warehouse"
)

// T-488: 発注と入荷までの日数は、在庫のシステムの表。写せる表に入り、置き場のファイルと明細のデータセットが決まる（docs/adr/0066-order-lead-time.md）
func TestOrdersAndLeadTimesAreInventoryTables(t *testing.T) {
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]struct {
		whole bool
		file  string
		sums  []string
	}{
		"purchase_orders": {false, "inventory/purchase_orders/2026-09.csv", []string{"units"}},
		"lead_times":      {true, "inventory/lead_times/all.csv", nil},
	} {
		table, err := warehouse.ParseTable(name)
		if err != nil {
			t.Fatal(err)
		}
		if table.System != warehouse.SystemInventory || table.Whole != want.whole || table.Dataset() != "storechat_raw_inventory" ||
			table.File(month) != want.file || !slices.Equal(table.Sums(), want.sums) {
			t.Errorf("%s: システム %q、一覧 %v、データセット %q、ファイル %q、合計の列 %v",
				name, table.System, table.Whole, table.Dataset(), table.File(month), table.Sums())
		}
		if !slices.ContainsFunc(warehouse.Tables, func(listed warehouse.Table) bool { return listed.Name == name }) {
			t.Errorf("%s が、写せる表の一覧（warehouse.Tables）に入っていません", name)
		}
	}
}

// T-489: 発注の件数と数の合計が、送り状と置き場（BigQuery）で合わなければ、違いとして返す（バッチは、違いがあれば失敗で終わる）
func TestCheckLoadedNamesTheOrdersWhenTheUnitsDiffer(t *testing.T) {
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	tasks := []warehouse.Task{{Table: table(t, "purchase_orders"), Month: month}, {Table: table(t, "lead_times")}}
	landing := &fakeLanding{manifests: map[string]warehouse.Manifest{
		"purchase_orders 2026-09": {Rows: 5200, Sums: map[string]int64{"units": 98000}},
		"lead_times":              {Rows: 200},
	}}

	differences, err := warehouse.CheckLoaded(context.Background(), landing, "BigQuery", fakeTotals{totals: map[string]warehouse.Manifest{
		"purchase_orders 2026-09": {Rows: 5200, Sums: map[string]int64{"units": 97990}},
		"lead_times":              {Rows: 199},
	}}, tasks, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := describeDifferences(differences),
		"purchase_orders 2026-09: units（送り状 98000、BigQuery 97990） / lead_times: 件数（送り状 200、BigQuery 199）"; got != want {
		t.Errorf("違い:\n%s\n期待:\n%s", got, want)
	}
}

// T-489: 入荷までの日数は商品を指すので、商品の後に配る。日次の表（発注を含む）より前
func TestDeliverWritesTheLeadTimesAfterTheProducts(t *testing.T) {
	tasks, aggregates := deliveryTasks(t)
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	tasks = append([]warehouse.Task{{Table: table(t, "lead_times")}, {Table: table(t, "purchase_orders"), Month: month}}, tasks...)
	fake := &fakeDelivery{rows: 2}

	if _, err := warehouse.Deliver(context.Background(), fake, fake, tasks, fake, fake, aggregates, 8); err != nil {
		t.Fatal(err)
	}
	position := func(prefix string) int {
		for i, label := range fake.written {
			if strings.HasPrefix(label, prefix) {
				return i
			}
		}
		t.Fatalf("%s を書いていません: %v", prefix, fake.written)
		return -1
	}
	leads := position("lead_times")
	if position("products") > leads {
		t.Errorf("products より先に lead_times を書いています: %v", fake.written)
	}
	for _, daily := range []string{"purchase_orders", "sales_daily"} {
		if leads > position(daily) {
			t.Errorf("日次の表（%s）より後に lead_times を書いています: %v", daily, fake.written)
		}
	}
}
