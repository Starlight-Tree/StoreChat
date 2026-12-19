package warehouse_test

import (
	"context"
	"testing"

	"storechat/internal/warehouse"
)

// fakeStoreTotals は、BigQuery かアプリの DB の、件数と合計の代わり。
type fakeStoreTotals struct {
	fakeTotals
	aggregates map[string]warehouse.Manifest // 「集計 月」
}

func (f fakeStoreTotals) AggregateTotals(_ context.Context, aggregate warehouse.Aggregate, month warehouse.Month) (warehouse.Manifest, error) {
	return f.aggregates[aggregate.Name+" "+month.String()], f.err
}

// T-328: BigQuery とアプリの DB の件数と合計を、日次の表・一覧・集計の表で比べる。同じなら違いは 0
func TestCheckDeliveredComparesTheWarehouseWithTheAppDatabase(t *testing.T) {
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	tasks := checkTasks(t)
	aggregates := []warehouse.AggregateTask{{Aggregate: warehouse.Aggregate{Name: "agg_store_hour_month"}, Month: month}}
	totals := func(units, hourly, stores int64) fakeStoreTotals {
		return fakeStoreTotals{
			fakeTotals: fakeTotals{totals: map[string]warehouse.Manifest{
				"sales_daily 2026-09": {Rows: 2, Sums: map[string]int64{"units": units, "sales_amount": 2600}},
				"stores":              {Rows: stores},
			}},
			aggregates: map[string]warehouse.Manifest{"agg_store_hour_month 2026-09": {Rows: 140, Sums: map[string]int64{"sales_amount": hourly}}},
		}
	}

	same, err := warehouse.CheckDelivered(context.Background(), totals(14, 500, 10), totals(14, 500, 10), tasks, aggregates, 4)
	if err != nil || len(same) != 0 {
		t.Errorf("同じ: %s %v", describeDifferences(same), err)
	}
	different, err := warehouse.CheckDelivered(context.Background(), totals(14, 500, 10), totals(13, 400, 9), tasks, aggregates, 1)
	if err != nil {
		t.Fatal(err)
	}
	want := "sales_daily 2026-09: units（BigQuery 14、DB 13） / stores: 件数（BigQuery 10、DB 9） / agg_store_hour_month 2026-09: sales_amount（BigQuery 500、DB 400）"
	if got := describeDifferences(different); got != want {
		t.Errorf("違い:\n%s\n期待:\n%s", got, want)
	}
}

// T-328: 集計の表の、足し算できる列
func TestAggregatesKnowTheirSumColumns(t *testing.T) {
	for _, aggregate := range warehouse.Aggregates {
		if len(aggregate.Sums()) == 0 {
			t.Errorf("%s に、合計を比べる列がありません", aggregate.Name)
		}
	}
}
