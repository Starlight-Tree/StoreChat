package warehouse_test

import (
	"errors"
	"testing"
	"time"

	"storechat/internal/warehouse"
)

// T-233: 月は「2026-09」の形で読む。その月の最初の日・次の月の最初の日・区切りの名前（BigQuery の「表$YYYYMM」）を返す
func TestMonthKnowsItsDaysAndPartition(t *testing.T) {
	cases := []struct{ text, start, end, partition string }{
		{"2026-09", "2026-09-01", "2026-10-01", "202609"},
		{"2026-12", "2026-12-01", "2027-01-01", "202612"}, // 年をまたぐ
		{"2024-02", "2024-02-01", "2024-03-01", "202402"}, // うるう年
	}
	for _, c := range cases {
		month, err := warehouse.ParseMonth(c.text)
		if err != nil {
			t.Errorf("%s: %v", c.text, err)
			continue
		}
		if got := month.Start().Format(time.DateOnly); got != c.start {
			t.Errorf("%s の最初の日: %s（期待は %s）", c.text, got, c.start)
		}
		if got := month.End().Format(time.DateOnly); got != c.end {
			t.Errorf("%s の次の月の最初の日: %s（期待は %s）", c.text, got, c.end)
		}
		if got := month.Partition(); got != c.partition {
			t.Errorf("%s の区切りの名前: %s（期待は %s）", c.text, got, c.partition)
		}
		if got := month.String(); got != c.text {
			t.Errorf("%s を文字に戻すと %s", c.text, got)
		}
	}
}

// T-233: 月でない文字は断る
func TestParseMonthRejectsOtherForms(t *testing.T) {
	for _, text := range []string{"", "2026-13", "2026-00", "2026-9", "202609", "2026-09-01", "abcd-ef", " 2026-09"} {
		if month, err := warehouse.ParseMonth(text); !errors.Is(err, warehouse.ErrInvalidMonth) {
			t.Errorf("%q: %v, %v（期待は ErrInvalidMonth）", text, month, err)
		}
	}
}
