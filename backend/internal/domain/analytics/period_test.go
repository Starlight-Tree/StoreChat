package analytics_test

import (
	"testing"
	"time"

	"storechat/internal/domain/analytics"
)

func day(value string) *time.Time {
	parsed, err := time.Parse(time.DateOnly, value)
	if err != nil {
		panic(err)
	}
	return &parsed
}

func expectPeriod(t *testing.T, period analytics.RelativePeriod, lastDay, from, to string) {
	t.Helper()
	gotFrom, gotTo, err := analytics.ResolvePeriod(period, *day(lastDay))
	if err != nil {
		t.Fatalf("%s（最終日 %s）: %v", period, lastDay, err)
	}
	if gotFrom.Format(time.DateOnly) != from || gotTo.Format(time.DateOnly) != to {
		t.Errorf("%s（最終日 %s）: %s〜%s（期待は %s〜%s）",
			period, lastDay, gotFrom.Format(time.DateOnly), gotTo.Format(time.DateOnly), from, to)
	}
}

// T-36
func TestThisAndLastMonthFollowTheLastDayOfData(t *testing.T) {
	expectPeriod(t, analytics.ThisMonth, "2026-11-30", "2026-11-01", "2026-11-30")
	expectPeriod(t, analytics.LastMonth, "2026-11-30", "2026-10-01", "2026-10-31")
	// 月の途中でデータが終わるときの「今月」は、その日まで
	expectPeriod(t, analytics.ThisMonth, "2026-12-05", "2026-12-01", "2026-12-05")
	expectPeriod(t, analytics.LastMonth, "2026-12-05", "2026-11-01", "2026-11-30")
}

// T-37
func TestLastFourWeeksAreThe28DaysEndingOnTheLastDay(t *testing.T) {
	expectPeriod(t, analytics.Last4Weeks, "2026-11-30", "2026-11-03", "2026-11-30")
	expectPeriod(t, analytics.Last4Weeks, "2026-01-10", "2025-12-14", "2026-01-10")
}

// T-38
func TestLastMonthInJanuaryIsDecemberOfThePreviousYear(t *testing.T) {
	expectPeriod(t, analytics.LastMonth, "2026-01-15", "2025-12-01", "2025-12-31")
}
