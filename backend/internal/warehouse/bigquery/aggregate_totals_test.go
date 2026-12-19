package bigquery_test

import (
	"context"
	"strings"
	"testing"

	"storechat/internal/warehouse"
	"storechat/internal/warehouse/bigquery"
)

// T-328: 集計の表の件数と合計を、その月だけ、課金の上限を付けて出す
func TestAggregateTotalsCountsAndSumsTheMonth(t *testing.T) {
	fake := &fakeAnswer{columns: []string{"row_count", "sales_amount", "units"}, values: []string{"200", "5000", "30"}}
	_, month := parsed(t, "sales_daily", "2026-09")

	totals, err := bigquery.NewChecker(fake.client(t), mart).AggregateTotals(context.Background(), warehouse.Aggregate{Name: "agg_product_month"}, month)
	if err != nil {
		t.Fatal(err)
	}
	if totals.Rows != 200 || totals.Sums["sales_amount"] != 5000 || totals.Sums["units"] != 30 {
		t.Errorf("件数と合計: %+v", totals)
	}
	asked := fake.asked[0]
	for _, want := range []string{"storechat_mart.agg_product_month", "SUM(sales_amount)", "SUM(units)", "year_month = @start"} {
		if !strings.Contains(asked.Query, want) {
			t.Errorf("SQL に %q がありません:\n%s", want, asked.Query)
		}
	}
	if asked.MaximumBytesBilled != "104857600" {
		t.Errorf("課金の上限: %q", asked.MaximumBytesBilled)
	}
}
