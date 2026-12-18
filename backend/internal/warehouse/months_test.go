package warehouse_test

import (
	"strings"
	"testing"

	"storechat/internal/warehouse"
)

// T-241: 最初の月から最後の月までの全部の月を、順に返す。年をまたいでも抜けず、最初と最後の月も入る
func TestMonthsListsEveryMonthFromFirstToLast(t *testing.T) {
	cases := []struct {
		name        string
		first, last string
		want        string // 月を空白で区切った並び
	}{
		{"1 か月", "2026-09", "2026-09", "2026-09"},
		{"3 か月", "2026-08", "2026-10", "2026-08 2026-09 2026-10"},
		{"年をまたぐ", "2025-11", "2026-02", "2025-11 2025-12 2026-01 2026-02"},
		{"最初が最後より後なら、空", "2026-10", "2026-09", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			first, err := warehouse.ParseMonth(c.first)
			if err != nil {
				t.Fatal(err)
			}
			last, err := warehouse.ParseMonth(c.last)
			if err != nil {
				t.Fatal(err)
			}

			var got []string
			for _, month := range warehouse.Months(first, last) {
				got = append(got, month.String())
			}
			if strings.Join(got, " ") != c.want {
				t.Errorf("月の並び: %q（期待は %q）", strings.Join(got, " "), c.want)
			}
		})
	}
}
