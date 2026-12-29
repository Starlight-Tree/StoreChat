package http_test

import (
	"net/http"
	"reflect"
	"testing"
	"time"
)

// T-732: 月ごとの集計の返事に、集計した期間と、比べた前の年の期間が入る（docs/adr/0088-month-to-date.md）
func TestMonthlyReportHasThePeriods(t *testing.T) {
	f := newFake()
	report := knownReport()
	report.Month = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	report.From, report.To = report.Month, time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	report.CompareFrom, report.CompareTo = time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2025, 12, 12, 0, 0, 0, 0, time.UTC)
	f.monthly = report
	got := send(f.server(), http.MethodGet, "/reports/monthly", "")
	if got.Code != http.StatusOK {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	body := decode(t, got)
	for name, want := range map[string]any{
		"period":         map[string]any{"from": "2026-12-01", "to": "2026-12-12"},
		"compare_period": map[string]any{"from": "2025-12-01", "to": "2025-12-12"},
	} {
		if !reflect.DeepEqual(body[name], want) {
			t.Errorf("%s: %v（期待は %v）", name, body[name], want)
		}
	}
}
