package postgres_test

import (
	"context"
	"testing"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/postgres"
)

// T-247。データは e2e/fixture.sql（売上は 2026-08-31 から 2026-11-30 まで）
func TestSpanIsTheFirstAndLastMonthWithSales(t *testing.T) {
	source := postgres.NewSource(dbtest.WithFixture(t))

	first, last, found, err := source.Span(context.Background(), warehouse.Table{Name: "sales_daily"})
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("売上があるのに、「ない」と返しました")
	}
	if first.String() != "2026-08" || last.String() != "2026-11" {
		t.Errorf("期間: %s から %s（期待は 2026-08 から 2026-11）", first, last)
	}
}

// T-247: 売上が 1 行もないときは、「ない」と返し、失敗にしない
func TestSpanWithoutSalesIsNotFoundAndNotAnError(t *testing.T) {
	source := postgres.NewSource(dbtest.New(t))

	_, _, found, err := source.Span(context.Background(), warehouse.Table{Name: "sales_daily"})
	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Error("売上が 1 行もないのに、「ある」と返しました")
	}
}
