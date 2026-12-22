package warehouse_test

import (
	"context"
	"testing"

	"storechat/internal/warehouse"
)

// T-399: 入庫の予定は、在庫のシステムの一覧の表。写せる表に入り、置き場のファイルと明細のデータセットが決まる（docs/adr/0052-stock-outlook.md）
func TestDeliverySchedulesAreAnInventoryMasterTable(t *testing.T) {
	table, err := warehouse.ParseTable("delivery_schedules")
	if err != nil {
		t.Fatal(err)
	}
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	if table.System != warehouse.SystemInventory || !table.Whole || table.Dataset() != "storechat_raw_inventory" ||
		table.File(month) != "inventory/delivery_schedules/all.csv" || len(table.Sums()) != 0 {
		t.Errorf("システム %q、一覧 %v、データセット %q、ファイル %q、合計の列 %v",
			table.System, table.Whole, table.Dataset(), table.File(month), table.Sums())
	}
	found := false
	for _, listed := range warehouse.Tables {
		found = found || listed.Name == "delivery_schedules"
	}
	if !found {
		t.Error("写せる表の一覧（warehouse.Tables）に入っていません")
	}
}

// T-400: 入庫の予定の件数が、送り状と置き場（BigQuery）で合わなければ、違いとして返す（バッチは、違いがあれば失敗で終わる）
func TestCheckLoadedNamesTheDeliverySchedulesWhenTheCountsDiffer(t *testing.T) {
	tasks := []warehouse.Task{{Table: table(t, "delivery_schedules")}}
	landing := &fakeLanding{manifests: map[string]warehouse.Manifest{"delivery_schedules": {Rows: 140}}}

	differences, err := warehouse.CheckLoaded(context.Background(), landing, "BigQuery",
		fakeTotals{totals: map[string]warehouse.Manifest{"delivery_schedules": {Rows: 139}}}, tasks, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := describeDifferences(differences), "delivery_schedules: 件数（送り状 140、BigQuery 139）"; got != want {
		t.Errorf("違い:\n%s\n期待:\n%s", got, want)
	}

	differences, err = warehouse.CheckLoaded(context.Background(), landing, "BigQuery",
		fakeTotals{totals: map[string]warehouse.Manifest{"delivery_schedules": {Rows: 140}}}, tasks, 1)
	if err != nil || len(differences) != 0 {
		t.Errorf("合っているときは違いなし: %v %v", differences, err)
	}
}
