package warehouse_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"storechat/internal/warehouse"
)

// fakeTotals は、置き場（BigQuery）の表の件数と合計の代わり。「表 月」（一覧の表は「表」）ごとに決める。
type fakeTotals struct {
	totals map[string]warehouse.Manifest
	err    error
}

func (f fakeTotals) Totals(_ context.Context, table warehouse.Table, month warehouse.Month) (warehouse.Manifest, error) {
	key := table.Name
	if !table.Whole {
		key += " " + month.String()
	}
	return f.totals[key], f.err
}

// describeDifferences は、違いを「表 月: 項目、項目」の形にする。
func describeDifferences(differences []warehouse.TableDifference) string {
	var lines []string
	for _, d := range differences {
		lines = append(lines, fmt.Sprintf("%s: %s", d.Label, strings.Join(d.Items, "、")))
	}
	return strings.Join(lines, " / ")
}

func checkTasks(t *testing.T) []warehouse.Task {
	t.Helper()
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	return []warehouse.Task{{Table: table(t, "sales_daily"), Month: month}, {Table: table(t, "stores")}}
}

func sent() *fakeLanding {
	return &fakeLanding{manifests: map[string]warehouse.Manifest{
		"sales_daily 2026-09": {Rows: 2, Sums: map[string]int64{"units": 14, "sales_amount": 2600}},
		"stores":              {Rows: 10},
	}}
}

// T-319: 送り状と、置き場（BigQuery）の件数と合計が全部同じなら、違いは 0
func TestCheckLoadedFindsNoDifference(t *testing.T) {
	totals := fakeTotals{totals: map[string]warehouse.Manifest{
		"sales_daily 2026-09": {Rows: 2, Sums: map[string]int64{"units": 14, "sales_amount": 2600}},
		"stores":              {Rows: 10},
	}}
	differences, err := warehouse.CheckLoaded(context.Background(), sent(), "BigQuery", totals, checkTasks(t), 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(differences) != 0 {
		t.Errorf("違い: %s", describeDifferences(differences))
	}
}

// T-319: 件数か合計が違うときは、表と月ごとに、違う項目を返す
func TestCheckLoadedNamesWhatDiffers(t *testing.T) {
	totals := fakeTotals{totals: map[string]warehouse.Manifest{
		"sales_daily 2026-09": {Rows: 1, Sums: map[string]int64{"units": 14, "sales_amount": 2000}},
		"stores":              {Rows: 9},
	}}
	differences, err := warehouse.CheckLoaded(context.Background(), sent(), "BigQuery", totals, checkTasks(t), 1)
	if err != nil {
		t.Fatal(err)
	}
	want := "sales_daily 2026-09: 件数（送り状 2、BigQuery 1）、sales_amount（送り状 2600、BigQuery 2000） / stores: 件数（送り状 10、BigQuery 9）"
	if got := describeDifferences(differences); got != want {
		t.Errorf("違い:\n%s\n期待:\n%s", got, want)
	}
}

// T-319: 件数と合計を出せなければ、表と月を付けたエラーを返す
func TestCheckLoadedNamesTheTableWhenTotalsFail(t *testing.T) {
	boom := errors.New("BigQuery が断りました")
	_, err := warehouse.CheckLoaded(context.Background(), sent(), "BigQuery", fakeTotals{err: boom}, checkTasks(t)[:1], 4)
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "sales_daily 2026-09") {
		t.Errorf("エラー: %v", err)
	}
}
