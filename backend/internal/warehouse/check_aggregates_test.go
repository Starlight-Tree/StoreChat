package warehouse_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"storechat/internal/warehouse"
)

// fakeAggregateChecker は、「集計 月」ごとに、違う項目を決める。
type fakeAggregateChecker struct {
	items map[string][]string
	err   error
}

func (f fakeAggregateChecker) CheckAggregate(_ context.Context, aggregate warehouse.Aggregate, month warehouse.Month) ([]string, error) {
	return f.items[aggregate.Name+" "+month.String()], f.err
}

// T-321: 集計 × 月ごとに確かめ、違いがあった集計と月だけを、仕事の順に返す。失敗は、集計と月を付けて返す
func TestCheckAggregatesReturnsOnlyWhatDiffers(t *testing.T) {
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	tasks := []warehouse.AggregateTask{
		{Aggregate: warehouse.Aggregate{Name: "agg_store_month"}, Month: month},
		{Aggregate: warehouse.Aggregate{Name: "agg_product_month"}, Month: month},
	}
	checker := fakeAggregateChecker{items: map[string][]string{"agg_product_month 2026-09": {"units（明細との差 1）"}}}

	differences, err := warehouse.CheckAggregates(context.Background(), checker, tasks, 4)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := describeDifferences(differences), "agg_product_month 2026-09: units（明細との差 1）"; got != want {
		t.Errorf("違い: %s（期待は %s）", got, want)
	}

	boom := errors.New("BigQuery が断りました")
	_, err = warehouse.CheckAggregates(context.Background(), fakeAggregateChecker{err: boom}, tasks[:1], 1)
	if !errors.Is(err, boom) || !strings.Contains(err.Error(), "agg_store_month 2026-09") {
		t.Errorf("エラー: %v", err)
	}
}
