package postgres_test

import (
	"context"
	"strings"
	"testing"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse/postgres"
)

// lines は、問い合わせの 1 列目を、改行でつないで返す。
func lines(t *testing.T, ctx context.Context, query func(context.Context) ([]string, error)) string {
	t.Helper()
	got, err := query(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(got, "\n")
}

// T-489: 発注は、発注日の月ごとに入れ替えてアプリの DB に配られ、件数と数の合計を数えられる（docs/adr/0066-order-lead-time.md）
func TestReplaceMonthReplacesTheOrdersAndCountsTheirUnits(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.WithFixture(t)
	writer := postgres.NewWriter(pool)
	table := tableNamed(t, "purchase_orders")
	read := func(ctx context.Context) ([]string, error) {
		rows, err := pool.Query(ctx, "SELECT to_char(day_date, 'YYYY-MM-DD') || ',' || store_id || ',' || product_id || ',' || "+
			"to_char(arrives_on, 'YYYY-MM-DD') || ',' || units FROM purchase_orders ORDER BY day_date, store_id, product_id")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				return nil, err
			}
			out = append(out, line)
		}
		return out, rows.Err()
	}

	if _, err := writer.ReplaceMonth(ctx, table, monthOf(t, "2026-08"), strings.NewReader("2026-08-31,1,101,2026-09-01,12\n")); err != nil {
		t.Fatal(err)
	}
	// 9 月の最後の日に出した発注は、10 月に届く。区切るのは発注日
	const september = "2026-09-01,1,101,2026-09-03,8\n2026-09-30,2,102,2026-10-01,5\n"
	for round := 1; round <= 2; round++ { // 同じ配りを繰り返しても、同じ結果になる
		rows, err := writer.ReplaceMonth(ctx, table, monthOf(t, "2026-09"), strings.NewReader(september))
		if err != nil || rows != 2 {
			t.Fatalf("%d 回目: %d 行 %v", round, rows, err)
		}
		if got, want := lines(t, ctx, read), "2026-08-31,1,101,2026-09-01,12\n2026-09-01,1,101,2026-09-03,8\n2026-09-30,2,102,2026-10-01,5"; got != want {
			t.Errorf("%d 回目:\n%s\n期待:\n%s", round, got, want)
		}
	}

	totals, err := postgres.NewTotals(pool).Totals(ctx, table, monthOf(t, "2026-09"))
	if err != nil {
		t.Fatal(err)
	}
	if totals.Rows != 2 || totals.Sums["units"] != 13 || len(totals.Sums) != 1 {
		t.Errorf("9 月の件数と合計: %+v（2 行・数 13 のはず）", totals)
	}
}

// T-489: 入荷までの日数は、配られた分で丸ごと入れ替わる（ほかの表から指されていない）
func TestReplaceAllReplacesTheLeadTimes(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.WithFixture(t)
	writer := postgres.NewWriter(pool)
	table := tableNamed(t, "lead_times")
	read := func(ctx context.Context) ([]string, error) {
		rows, err := pool.Query(ctx, "SELECT product_id || ',' || lead_days FROM lead_times ORDER BY product_id")
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				return nil, err
			}
			out = append(out, line)
		}
		return out, rows.Err()
	}

	if rows, err := writer.ReplaceAll(ctx, table, strings.NewReader("101,2\n102,1\n")); err != nil || rows != 2 {
		t.Fatalf("1 回目: %d 行 %v", rows, err)
	}
	if got, want := lines(t, ctx, read), "101,2\n102,1"; got != want {
		t.Errorf("1 回目:\n%s\n期待:\n%s", got, want)
	}
	for round := 2; round <= 3; round++ { // 同じ配りを繰り返しても、同じ結果になる
		if rows, err := writer.ReplaceAll(ctx, table, strings.NewReader("101,1\n")); err != nil || rows != 1 {
			t.Fatalf("%d 回目: %d 行 %v", round, rows, err)
		}
		if got, want := lines(t, ctx, read), "101,1"; got != want {
			t.Errorf("%d 回目:\n%s\n期待:\n%s", round, got, want)
		}
	}
}
