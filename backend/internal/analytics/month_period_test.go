package analytics_test

import (
	"testing"
	"time"

	"storechat/internal/analytics"
)

// T-731: 集計した期間は、月の 1 日から、データのある最後の日まで。比べる期間は、チャットと同じずらし方（docs/adr/0088-month-to-date.md）
func TestMonthPeriodEndsAtTheLastDayOfData(t *testing.T) {
	for name, c := range map[string]struct{ month, last, to, beforeFrom, beforeTo string }{
		"月の途中まで": {"2026-12-01", "2026-12-12", "2026-12-12", "2025-12-01", "2025-12-12"},
		"1 日目":   {"2026-12-01", "2026-12-01", "2026-12-01", "2025-12-01", "2025-12-01"},
		"最後の日まで": {"2026-12-01", "2026-12-31", "2026-12-31", "2025-12-01", "2025-12-31"},
		"前の月（データは先まである）":   {"2026-11-01", "2026-12-12", "2026-11-30", "2025-11-01", "2025-11-30"},
		"29 日ある 2 月の途中":    {"2028-02-01", "2028-02-28", "2028-02-28", "2027-02-01", "2027-02-28"},
		"29 日ある 2 月の全部":    {"2028-02-01", "2028-02-29", "2028-02-29", "2027-02-01", "2027-02-28"},
		"前の年の 2 月が 29 日ある": {"2029-02-01", "2029-03-05", "2029-02-28", "2028-02-01", "2028-02-29"},
		"データが月より前で終わる":     {"2026-12-01", "2026-11-30", "2026-12-31", "2025-12-01", "2025-12-31"},
	} {
		from, to := analytics.MonthPeriod(*day(c.month), *day(c.last))
		beforeFrom, beforeTo := analytics.PeriodMonthsAgo(from, to, 12)
		for _, d := range []struct {
			what string
			got  time.Time
			want string
		}{{"最初の日", from, c.month}, {"最後の日", to, c.to}, {"前の年の最初の日", beforeFrom, c.beforeFrom}, {"前の年の最後の日", beforeTo, c.beforeTo}} {
			if got := d.got.Format(time.DateOnly); got != d.want {
				t.Errorf("%s: %s が %s（期待は %s）", name, d.what, got, d.want)
			}
		}
	}
}

// T-731: 月の途中までの集計か。期間のない集計は、まるごとの月とみなす
func TestReportOfAPartialMonth(t *testing.T) {
	for name, c := range map[string]struct {
		report analytics.MonthlyReport
		want   bool
	}{
		"月の途中まで": {analytics.MonthlyReport{Month: *day("2026-12-01"), From: *day("2026-12-01"), To: *day("2026-12-12")}, true},
		"月のまるごと": {analytics.MonthlyReport{Month: *day("2026-11-01"), From: *day("2026-11-01"), To: *day("2026-11-30")}, false},
		"期間がない":  {analytics.MonthlyReport{Month: *day("2026-11-01")}, false},
	} {
		if got := c.report.Partial(); got != c.want {
			t.Errorf("%s: %v（期待は %v）", name, got, c.want)
		}
	}
}
