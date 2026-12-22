package postgres_test

import (
	"context"
	"strings"
	"testing"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse/postgres"
)

// T-399: 入庫の予定は、配られた分で入れ替わる（配られた一覧に無い予定は消える。ほかの表から指されていない）
func TestReplaceAllReplacesTheDeliverySchedules(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.WithFixture(t)
	writer := postgres.NewWriter(pool)
	read := func() string {
		rows, err := pool.Query(ctx, "SELECT store_id || ',' || category_id || ',' || day_of_week FROM delivery_schedules ORDER BY 1")
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var lines []string
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				t.Fatal(err)
			}
			lines = append(lines, line)
		}
		return strings.Join(lines, "\n")
	}

	table := tableNamed(t, "delivery_schedules")
	rows, err := writer.ReplaceAll(ctx, table, strings.NewReader("1,1,1\n1,1,4\n2,1,2\n"))
	if err != nil || rows != 3 {
		t.Fatalf("1 回目: %d 行 %v", rows, err)
	}
	if got, want := read(), "1,1,1\n1,1,4\n2,1,2"; got != want {
		t.Errorf("1 回目:\n%s\n期待:\n%s", got, want)
	}

	// 予定が変わった配り直し。木曜（4）と渋谷店の分は無くなり、金曜（5）が足される
	for round := 2; round <= 3; round++ { // 同じ配りを繰り返しても、同じ結果になる
		rows, err = writer.ReplaceAll(ctx, table, strings.NewReader("1,1,1\n1,1,5\n"))
		if err != nil || rows != 2 {
			t.Fatalf("%d 回目: %d 行 %v", round, rows, err)
		}
		if got, want := read(), "1,1,1\n1,1,5"; got != want {
			t.Errorf("%d 回目:\n%s\n期待:\n%s", round, got, want)
		}
	}
}
