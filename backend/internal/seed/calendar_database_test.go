package seed_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
	"storechat/internal/seed"
	"storechat/migrations"
)

// calendarOf は、暦の行を、日付の順に 1 行 1 つの文字にする。
func calendarOf(t *testing.T, pool *pgxpool.Pool) []string {
	t.Helper()
	rows, err := pool.Query(context.Background(), "SELECT day_date::text || ' ' || day_of_week || ' ' || is_holiday || ' ' || is_long_holiday FROM calendar_days ORDER BY day_date")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// T-758: アプリの DB の暦は 2027-12-31 まであり、祝日が一覧と合う。前からある DB にも、migration で同じ日が入る
func TestTheCalendarReachesTheEndOf2027(t *testing.T) {
	ctx := context.Background()
	fresh := dbtest.New(t)
	if err := seed.Load(ctx, fresh, seed.Calendar(seed.Default()), time.Now()); err != nil {
		t.Fatal(err)
	}
	want := calendarOf(t, fresh)
	if len(want) != 1096+396 || want[0] != "2023-12-01 5 false false" || want[len(want)-1] != "2027-12-31 5 false true" {
		t.Fatalf("暦: %d 日、%q から %q", len(want), want[0], want[len(want)-1])
	}
	if holidays := number(t, fresh, "SELECT count(*) FROM calendar_days WHERE is_holiday AND day_date >= '2027-01-01'"); holidays != 17 {
		t.Errorf("2027 年の祝日: %d 日（17 日のはず）", holidays)
	}
	var last string
	if err := fresh.QueryRow(ctx, "SELECT info_value FROM dataset_info WHERE info_key = 'last_day'").Scan(&last); err != nil || last != "2026-11-30" {
		t.Errorf("固定のデータの最後の日: %q（%v）", last, err)
	}

	// 前からある DB: 2026-11-30 までの暦だけが入っている
	old := dbtest.New(t)
	for _, d := range full().Days {
		if _, err := old.Exec(ctx, "INSERT INTO calendar_days VALUES ($1, $2, $3, $4)", d.Date, d.DayOfWeek, d.IsHoliday, d.IsLongHoliday); err != nil {
			t.Fatal(err)
		}
	}
	sql, err := migrations.Files.ReadFile("025_calendar_2027.sql")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // 2 回流しても同じ
		if _, err := old.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	if got := calendarOf(t, old); fmt.Sprint(got) != fmt.Sprint(want) {
		for i := range min(len(got), len(want)) {
			if got[i] != want[i] {
				t.Fatalf("%d 行目: migration は %q、一覧は %q", i+1, got[i], want[i])
			}
		}
		t.Fatalf("migration のあとの暦: %d 日（%d 日のはず）", len(got), len(want))
	}
}
