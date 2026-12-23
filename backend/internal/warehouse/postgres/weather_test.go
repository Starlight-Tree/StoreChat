package postgres_test

import (
	"context"
	"strings"
	"testing"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse/postgres"
)

// T-448: 気温の表は、月ごとに入れ替えてアプリの DB に配られ、件数と気温の合計を数えられる（docs/adr/0062-weather.md）
func TestReplaceMonthReplacesTheWeatherAndCountsItsTotals(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.WithFixture(t)
	writer := postgres.NewWriter(pool)
	table := tableNamed(t, "weather_daily")
	read := func() string {
		rows, err := pool.Query(ctx, "SELECT to_char(day_date, 'YYYY-MM-DD') || ',' || region_id || ',' || mean_temp_tenths || ',' || normal_temp_tenths "+
			"FROM weather_daily ORDER BY day_date, region_id")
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

	const august = "2026-08-31,1,291,268\n"
	if _, err := writer.ReplaceMonth(ctx, table, monthOf(t, "2026-08"), strings.NewReader(august)); err != nil {
		t.Fatal(err)
	}
	const september = "2026-09-01,1,263,245\n2026-09-02,1,-5,240\n"
	for round := 1; round <= 2; round++ { // 同じ配りを繰り返しても、同じ結果になる
		rows, err := writer.ReplaceMonth(ctx, table, monthOf(t, "2026-09"), strings.NewReader(september))
		if err != nil || rows != 2 {
			t.Fatalf("%d 回目: %d 行 %v", round, rows, err)
		}
		if got, want := read(), "2026-08-31,1,291,268\n2026-09-01,1,263,245\n2026-09-02,1,-5,240"; got != want {
			t.Errorf("%d 回目:\n%s\n期待:\n%s", round, got, want)
		}
	}

	totals, err := postgres.NewTotals(pool).Totals(ctx, table, monthOf(t, "2026-09"))
	if err != nil {
		t.Fatal(err)
	}
	if totals.Rows != 2 || totals.Sums["mean_temp_tenths"] != 258 || totals.Sums["normal_temp_tenths"] != 485 {
		t.Errorf("9 月の件数と合計: %+v（2 行・実績 258・平年 485 のはず）", totals)
	}
}
