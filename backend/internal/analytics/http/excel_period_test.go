package http

import (
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"storechat/internal/analytics"
)

// partialReport は、excelReport と同じ数の、12 日まで進んだ 2026-12 の集計
func partialReport() analytics.MonthlyReport {
	date := func(year int, month time.Month, day int) time.Time {
		return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	}
	report := excelReport()
	report.Month = date(2026, 12, 1)
	report.From, report.To = date(2026, 12, 1), date(2026, 12, 12)
	report.CompareFrom, report.CompareTo = date(2025, 12, 1), date(2025, 12, 12)
	report.Trend = []analytics.TrendPoint{
		{Month: date(2026, 11, 1), Sales: 2600},
		{Month: date(2026, 12, 1), Sales: 2700, SalesLastYear: new(int64(600))},
	}
	return report
}

// T-733: 進行中の月は、前の年と比べるシート（売上・月別）の 1 行目に、比べた期間を書く。見出しは 2 行目、データは 3 行目から
func TestWorkbookOfAPartialMonthSaysThePeriod(t *testing.T) {
	file := openWorkbook(t, partialReport())
	const note = "2026-12 は、2026-12-01〜2026-12-12 の数。前年比は、2025-12-01〜2025-12-12 と比べた値"
	for sheet, cells := range map[string]map[string]string{
		"売上": {"A1": note, "A2": "店舗", "C2": "前年比", "A3": "新宿店", "B3": "900", "C3": "1.5", "A5": "合計", "B5": "2700"},
		"月別": {"A1": note, "A2": "月", "C2": "前年の同じ期間（円）", "A4": "2026-12", "B4": "2700", "C4": "600"},
		// 前の年と比べないシートは、今のまま
		"時間帯別": {"A1": "時", "A2": "8"},
		"在庫":   {"A1": "店舗", "A2": "新宿店"},
	} {
		for ref, want := range cells {
			if got := cell(t, file, sheet, ref); got != want {
				t.Errorf("%s %s: %q（期待は %q）", sheet, ref, got, want)
			}
		}
	}
	// 固定する行は、見出しまで
	for sheet, rows := range map[string]int{"売上": 2, "月別": 2, "在庫": 1} {
		panes, err := file.GetPanes(sheet)
		if err != nil {
			t.Fatal(err)
		}
		if panes.YSplit != rows {
			t.Errorf("%s の固定する行: %d（期待は %d）", sheet, panes.YSplit, rows)
		}
	}
	// 比べた期間は、数の形にならない文字のセル
	if kind, err := file.GetCellType("売上", "A1"); err != nil || kind == excelize.CellTypeNumber || kind == excelize.CellTypeUnset {
		t.Errorf("A1 は文字のセルのはず: %v %v", kind, err)
	}
}

// T-733: そろった月は、今のまま（1 行目が見出し）
func TestWorkbookOfAWholeMonthHasNoNote(t *testing.T) {
	report := excelReport()
	report.From, report.To = report.Month, report.Month.AddDate(0, 1, -1)
	report.CompareFrom, report.CompareTo = report.From.AddDate(-1, 0, 0), report.Month.AddDate(-1, 1, -1)
	file := openWorkbook(t, report)
	for ref, want := range map[string]string{"A1": "月", "C1": "前年の同じ月（円）", "A3": "2026-11"} {
		if got := cell(t, file, "月別", ref); got != want {
			t.Errorf("月別 %s: %q（期待は %q）", ref, got, want)
		}
	}
	if got := cell(t, file, "売上", "A1"); got != "店舗" {
		t.Errorf("売上 A1: %q", got)
	}
}
