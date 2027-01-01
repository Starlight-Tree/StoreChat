package main

import (
	"context"
	"strings"
	"testing"

	"storechat/internal/seed"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/files"
)

// T-337: batch local -latest は、月ごとの表は置き場の最後の月だけ、一覧の表は毎回、流す
func TestLatestRunTakesTheLastMonthAndEveryList(t *testing.T) {
	config := seed.Default()
	config.To = config.From.AddDate(0, 1, 2) // 2 つの月にまたがる
	config.Members = 100
	dir := t.TempDir()
	if err := seed.WriteSources(context.Background(), seed.NewDir(dir), seed.Generate(config), warehouse.Systems); err != nil {
		t.Fatal(err)
	}

	tasks, aggregates, err := planDelivery(context.Background(), files.NewLanding(dir), true)
	if err != nil {
		t.Fatal(err)
	}
	var monthly, lists []string
	for _, task := range tasks {
		if task.Table.Whole {
			lists = append(lists, task.Table.Name)
		} else {
			monthly = append(monthly, task.Table.Name+" "+task.Month.String())
		}
	}
	if got, want := strings.Join(monthly, ", "), "sales_daily 2024-01, inventory_daily 2024-01, purchase_orders 2024-01, store_daily 2024-01, hourly_sales 2024-01, member_visits 2024-01, weather_daily 2024-01"; got != want {
		t.Errorf("月ごとの表:\n%s\n期待:\n%s", got, want)
	}
	if len(lists) != 9 {
		t.Errorf("一覧の表: %v", lists)
	}
	for _, task := range aggregates {
		if task.Month.String() != "2024-01" {
			t.Errorf("集計の月: %s %s", task.Aggregate.Name, task.Month)
		}
	}
	if len(aggregates) != len(warehouse.Aggregates) {
		t.Errorf("集計の仕事: %d", len(aggregates))
	}
}

// T-338: DB から写す・書き戻すコマンドと、ファイルを受け取る・載せるコマンドは無くなり、使い方に出ない。verify は、手で流すコマンドとして残る
func TestUsageHasNoExportCommands(t *testing.T) {
	for _, gone := range []string{"export", "write-back", "batch receive", "batch load"} {
		if strings.Contains(usageText, gone) {
			t.Errorf("使い方に %q が残っています:\n%s", gone, usageText)
		}
	}
	for _, want := range []string{"batch verify", "batch run", "batch sync", "batch aggregate", "batch deliver", "batch check", "batch local"} {
		if !strings.Contains(usageText, want) {
			t.Errorf("使い方に %q がありません", want)
		}
	}
}
