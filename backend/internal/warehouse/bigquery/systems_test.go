package bigquery_test

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"storechat/internal/warehouse"
	"storechat/internal/warehouse/bigquery"
)

// T-320: 集計の SQL は、明細を、システムごとのデータセットから読む
func TestAggregateReadsTheDetailFromEachSystemDataset(t *testing.T) {
	const (
		pos       = "storechat_raw_pos."
		inventory = "storechat_raw_inventory."
		members   = "storechat_raw_members."
	)
	want := map[string][]string{
		"agg_store_month": {pos + "stores", pos + "sales_daily", pos + "store_daily",
			inventory + "inventory_daily", members + "member_visits"},
		"agg_product_month":       {pos + "products", pos + "sales_daily", inventory + "inventory_daily"},
		"agg_store_product_month": {pos + "stores", pos + "products", pos + "sales_daily", inventory + "inventory_daily"},
		"agg_store_hour_month":    {pos + "stores", pos + "hourly_sales"},
	}
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	for name, tables := range want {
		fake := &fakeQueryServer{}
		if err := newAggregator(t, fake).Aggregate(context.Background(), warehouse.Aggregate{Name: name}, month); err != nil {
			t.Fatal(err)
		}
		sql := fake.query.Configuration.Query.Query
		for _, table := range tables {
			if !strings.Contains(sql, table) {
				t.Errorf("%s の SQL が %s を読んでいません:\n%s", name, table, sql)
			}
		}
		for _, table := range warehouse.Tables {
			if regexp.MustCompile(`(FROM|JOIN)\s+` + table.Name + `\b`).MatchString(sql) {
				t.Errorf("%s の SQL が、データセットを付けずに %s を読んでいます", name, table.Name)
			}
		}
	}
}

func checkAggregate(t *testing.T, fake *fakeAnswer, name string) ([]string, error) {
	t.Helper()
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	return bigquery.NewChecker(fake.client(t), mart).CheckAggregate(context.Background(), warehouse.Aggregate{Name: name}, month)
}

// T-321: 集計の表の足し算できる列の合計を明細と比べ、キーが重なる行と、集計に無い店舗も数える。全部合えば、違いは 0
func TestCheckAggregateComparesTheTotalsWithTheDetail(t *testing.T) {
	cases := []struct {
		name    string
		columns []string // 問い合わせが返す列（違いの大きさ。0 なら合っている）
		sqlHas  []string
	}{
		{"agg_store_month", []string{"sales_amount", "units", "customers", "received", "member_amount", "duplicate_keys", "missing_stores"},
			[]string{"storechat_raw_pos.sales_daily", "storechat_raw_pos.store_daily", "storechat_raw_inventory.inventory_daily", "storechat_raw_members.member_visits"}},
		{"agg_product_month", []string{"sales_amount", "units", "duplicate_keys"}, []string{"storechat_raw_pos.sales_daily"}},
		{"agg_store_product_month", []string{"sales_amount", "units", "duplicate_keys", "missing_stores"}, []string{"storechat_raw_pos.sales_daily"}},
		{"agg_store_hour_month", []string{"sales_amount", "duplicate_keys", "missing_stores"}, []string{"storechat_raw_pos.hourly_sales"}},
	}
	for _, c := range cases {
		zeros := make([]string, len(c.columns))
		for i := range zeros {
			zeros[i] = "0"
		}
		fake := &fakeAnswer{columns: c.columns, values: zeros}
		items, err := checkAggregate(t, fake, c.name)
		if err != nil {
			t.Fatal(err)
		}
		if len(items) != 0 {
			t.Errorf("%s: 全部 0 なのに、違いがあります: %v", c.name, items)
		}
		asked := fake.asked[0]
		for _, want := range append(c.sqlHas, "storechat_mart."+c.name, "HAVING COUNT(*) > 1", "@start", "@end") {
			if !strings.Contains(asked.Query, want) {
				t.Errorf("%s: SQL に %q がありません:\n%s", c.name, want, asked.Query)
			}
		}
		for _, column := range c.columns {
			if !strings.Contains(asked.Query, "AS "+column) {
				t.Errorf("%s: SQL が %s を返しません", c.name, column)
			}
		}
		if asked.MaximumBytesBilled != "104857600" || asked.params() != "start=DATE:2026-09-01 end=DATE:2026-10-01" {
			t.Errorf("%s: 課金の上限 %q、値 %s", c.name, asked.MaximumBytesBilled, asked.params())
		}
	}
}

// T-321: 違う項目を返す。知らない集計は、BigQuery を呼ばずに断る
func TestCheckAggregateNamesWhatDiffers(t *testing.T) {
	fake := &fakeAnswer{columns: []string{"sales_amount", "units", "duplicate_keys", "missing_stores"}, values: []string{"-100", "0", "2", "1"}}
	items, err := checkAggregate(t, fake, "agg_store_product_month")
	if err != nil {
		t.Fatal(err)
	}
	want := "sales_amount（明細との差 -100）、キーが重なる組 2、集計に無い店舗 1"
	if got := strings.Join(items, "、"); got != want {
		t.Errorf("違い: %s（期待は %s）", got, want)
	}

	unknown := &fakeAnswer{}
	if _, err := checkAggregate(t, unknown, "agg_unknown"); err == nil || len(unknown.asked) != 0 {
		t.Errorf("知らない集計: %v、問い合わせ %d 回", err, len(unknown.asked))
	}
}
