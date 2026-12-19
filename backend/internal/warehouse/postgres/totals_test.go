package postgres_test

import (
	"context"
	"testing"

	"storechat/internal/warehouse"
	"storechat/internal/warehouse/postgres"
)

// T-328: アプリの DB の日次の表・一覧・集計の表の、件数と合計を出す
func TestTotalsCountsAndSumsTheAppDatabase(t *testing.T) {
	ctx := context.Background()
	pool := withVisits(t)
	totals := postgres.NewTotals(pool)
	september := monthOf(t, "2026-09")

	var rows, units, amount int64
	if err := pool.QueryRow(ctx, "SELECT count(*), sum(units), sum(sales_amount) FROM sales_daily WHERE day_date >= '2026-09-01' AND day_date < '2026-10-01'").
		Scan(&rows, &units, &amount); err != nil {
		t.Fatal(err)
	}
	got, err := totals.Totals(ctx, tableNamed(t, "sales_daily"), september)
	if err != nil {
		t.Fatal(err)
	}
	if rows == 0 || got.Rows != rows || got.Sums["units"] != units || got.Sums["sales_amount"] != amount || len(got.Sums) != 2 {
		t.Errorf("売上: %+v（期待は %d 件、%d、%d）", got, rows, units, amount)
	}
	members, err := totals.Totals(ctx, tableNamed(t, "members"), warehouse.Month{})
	if err != nil || members.Rows != 2 || len(members.Sums) != 0 {
		t.Errorf("会員: %+v %v", members, err)
	}
	empty, err := totals.Totals(ctx, tableNamed(t, "member_visits"), monthOf(t, "2026-07"))
	if err != nil || empty.Rows != 0 || empty.Sums["amount"] != 0 {
		t.Errorf("行がない月: %+v %v", empty, err)
	}

	if _, err := pool.Exec(ctx, "INSERT INTO agg_store_hour_month (year_month, store_id, hour, sales_amount) VALUES ('2026-09-01', 1, 8, 100), ('2026-09-01', 1, 9, 50), ('2026-08-01', 1, 8, 7)"); err != nil {
		t.Fatal(err)
	}
	aggregated, err := totals.AggregateTotals(ctx, warehouse.Aggregate{Name: "agg_store_hour_month"}, september)
	if err != nil || aggregated.Rows != 2 || aggregated.Sums["sales_amount"] != 150 {
		t.Errorf("集計の表: %+v %v", aggregated, err)
	}
	if _, err := totals.AggregateTotals(ctx, warehouse.Aggregate{Name: "users"}, september); err == nil {
		t.Error("知らない集計を、受け付けました")
	}
}
