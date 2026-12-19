package warehouse_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"storechat/internal/warehouse"
)

// fakeLanding は、置き場の代わり。表ごとに、置いてある月を決める。
type fakeLanding struct {
	months    map[string][]string           // 表の名前 -> 月（一覧の表は "all"）
	manifests map[string]warehouse.Manifest // 「表 月」-> 送り状
	err       error
}

func (f *fakeLanding) Months(_ context.Context, table warehouse.Table) ([]warehouse.Month, error) {
	if f.err != nil {
		return nil, f.err
	}
	var months []warehouse.Month
	for _, text := range f.months[table.Name] {
		if text == "all" {
			months = append(months, warehouse.Month{})
			continue
		}
		month, err := warehouse.ParseMonth(text)
		if err != nil {
			return nil, err
		}
		months = append(months, month)
	}
	return months, nil
}

func (f *fakeLanding) Manifest(_ context.Context, table warehouse.Table, month warehouse.Month) (warehouse.Manifest, error) {
	key := table.Name
	if !table.Whole {
		key += " " + month.String()
	}
	manifest, ok := f.manifests[key]
	if !ok {
		return warehouse.Manifest{}, errors.New("送り状がありません")
	}
	return manifest, nil
}

func (f *fakeLanding) Location(table warehouse.Table, month warehouse.Month) string {
	return "gs://landing/" + table.File(month)
}

func table(t *testing.T, name string) warehouse.Table {
	t.Helper()
	table, err := warehouse.ParseTable(name)
	if err != nil {
		t.Fatal(err)
	}
	return table
}

// T-315: 載せる仕事は、表ごとに、置き場にある最初の月から最後の月まで作る。一覧の表は 1 つずつ。ファイルがない表は作らない
func TestPlanLoadsFollowsTheMonthsInTheLanding(t *testing.T) {
	landing := &fakeLanding{months: map[string][]string{
		"sales_daily":     {"2026-07", "2026-09"}, // 間の 8 月も作る
		"inventory_daily": {"2026-09"},
		"stores":          {"all"},
		// member_visits と products は、ファイルがない
	}}
	tables := []warehouse.Table{table(t, "sales_daily"), table(t, "inventory_daily"), table(t, "member_visits"), table(t, "stores"), table(t, "products")}

	for _, c := range []struct {
		latestOnly bool
		want       string
	}{
		{false, "sales_daily 2026-07, sales_daily 2026-08, sales_daily 2026-09, inventory_daily 2026-09, stores 0001-01"},
		{true, "sales_daily 2026-09, inventory_daily 2026-09, stores 0001-01"},
	} {
		tasks, err := warehouse.PlanLoads(context.Background(), landing, tables, c.latestOnly)
		if err != nil {
			t.Fatal(err)
		}
		if got := describe(tasks); got != c.want {
			t.Errorf("最後の月だけ %v:\n%s\n期待:\n%s", c.latestOnly, got, c.want)
		}
	}
}

// T-315: 置き場を読めなければ、表を付けたエラーを返す
func TestPlanLoadsNamesTheTableWhenTheLandingCannotBeRead(t *testing.T) {
	boom := errors.New("置き場に届きません")
	_, err := warehouse.PlanLoads(context.Background(), &fakeLanding{err: boom}, []warehouse.Table{table(t, "sales_daily")}, false)
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "sales_daily") {
		t.Errorf("エラー: %v", err)
	}
}
