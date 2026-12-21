package http

import (
	"bytes"
	"math"
	"strconv"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"storechat/internal/analytics"
)

// 2026-11 の、新宿店と渋谷店。商品は 2 つ
func excelReport() analytics.MonthlyReport {
	shinjuku := analytics.Sums{Sales: 900, Units: 5, Customers: 9, MonthEndStock: 5, Received: 10, StockoutItemDays: 1, ItemDays: 4,
		StockDaySum: 30, StockDays: 2, Visits: 6, VisitingMembers: 3, RepeatMembers: 2, MemberAmount: 450}
	shibuya := analytics.Sums{Sales: 1800, Units: 9, Customers: 12, MonthEndStock: 6, Received: 4, StockoutItemDays: 1, ItemDays: 2,
		StockDaySum: 36, StockDays: 2, Visits: 4, VisitingMembers: 2, RepeatMembers: 1, MemberAmount: 600}
	lastYear := analytics.Sums{Sales: 600, Customers: 6}
	return analytics.MonthlyReport{
		Month: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		Total: analytics.Figures{Sums: shinjuku.Plus(shibuya), LastYear: &lastYear},
		Stores: []analytics.StoreFigures{
			{StoreID: 1, StoreName: "新宿店", Figures: analytics.Figures{Sums: shinjuku, LastYear: &lastYear}},
			{StoreID: 2, StoreName: "渋谷店", Figures: analytics.Figures{Sums: shibuya}},
		},
		Trend: []analytics.TrendPoint{
			{Month: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), Sales: 2600},
			{Month: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), Sales: 2700, SalesLastYear: new(int64(600))},
		},
		Hours: []analytics.HourSales{{Hour: 8, Sales: 50}, {Hour: 9, Sales: 300}},
		Products: []analytics.ProductMonth{
			{ProductID: 101, ProductName: "牛乳 1L", CategoryID: 1, CategoryName: "飲料", Sales: 1500, Units: 8, StockoutDays: 1, ItemDays: 4, Rank: 1, CumulativeSales: 1500, Class: "A"},
			{ProductID: 103, ProductName: "パン", CategoryID: 2, CategoryName: "食品", Sales: 300, Units: 1, ItemDays: 4, Rank: 2, CumulativeSales: 1800, Class: "C"},
		},
	}
}

//go:fix inline
func ptr[T any](v T) *T { return new(v) }

func openWorkbook(t *testing.T, report analytics.MonthlyReport) *excelize.File {
	t.Helper()
	data, err := monthlyWorkbook(report)
	if err != nil {
		t.Fatal(err)
	}
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("xlsx として読めません: %v", err)
	}
	t.Cleanup(func() { _ = file.Close() })
	return file
}

func cell(t *testing.T, file *excelize.File, sheet, ref string) string {
	t.Helper()
	// 表示の書式（%・桁区切り）をかけない、セルの値そのもの
	value, err := file.GetCellValue(sheet, ref, excelize.Options{RawCellValue: true})
	if err != nil {
		t.Fatal(err)
	}
	return value
}

func number(t *testing.T, file *excelize.File, sheet, ref string) float64 {
	t.Helper()
	value, err := strconv.ParseFloat(cell(t, file, sheet, ref), 64)
	if err != nil {
		t.Fatalf("%s %s は数ではありません: %v", sheet, ref, err)
	}
	return value
}

// T-280
func TestWorkbookHasTheSheets(t *testing.T) {
	file := openWorkbook(t, excelReport())
	want := []string{"売上", "月別", "時間帯別", "商品", "カテゴリ別", "在庫", "会員の来店"}
	got := file.GetSheetList()
	if len(got) != len(want) {
		t.Fatalf("シート: %v（期待は %v）", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("シート %d: %q（期待は %q）", i, got[i], want[i])
		}
	}
}

// T-280: 売上のシート。1 行目は見出し、店舗の行、最後に合計。数は、数のセルに入る
func TestWorkbookSalesSheet(t *testing.T) {
	file := openWorkbook(t, excelReport())
	for ref, want := range map[string]string{
		"A1": "店舗", "B1": "売上（円）", "C1": "前年比", "D1": "客数（人）", "E1": "客単価（円）", "F1": "割合",
		"A2": "新宿店", "B2": "900", "D2": "9", "E2": "100",
		"A3": "渋谷店", "B3": "1800", "D3": "12", "E3": "150",
		"A4": "合計", "B4": "2700", "D4": "21",
	} {
		if got := cell(t, file, "売上", ref); got != want {
			t.Errorf("売上 %s: %q（期待は %q）", ref, got, want)
		}
	}
	// 前年比は 900 ÷ 600。渋谷店は前の年がないので空
	if got := cell(t, file, "売上", "C2"); got != "1.5" {
		t.Errorf("新宿店の前年比: %q", got)
	}
	if got := cell(t, file, "売上", "C3"); got != "" {
		t.Errorf("渋谷店の前年比は空のはず: %q", got)
	}
	// 数は、文字ではなく数のセル（Excel で合計できる）
	// excelize は、型の印（t）のない数のセルを CellTypeUnset と返す。文字のセルなら SharedString か InlineString になる
	cellType, err := file.GetCellType("売上", "B2")
	if err != nil || (cellType != excelize.CellTypeUnset && cellType != excelize.CellTypeNumber) {
		t.Errorf("B2 は数のセルのはず: %v %v", cellType, err)
	}
	if cellType, err := file.GetCellType("売上", "A2"); err != nil || cellType == excelize.CellTypeUnset || cellType == excelize.CellTypeNumber {
		t.Errorf("A2 は文字のセルのはず: %v %v", cellType, err)
	}
	// 店舗が 1 つのときは、合計の行を付けない
	one := excelReport()
	one.Stores = one.Stores[:1]
	if got := cell(t, openWorkbook(t, one), "売上", "A3"); got != "" {
		t.Errorf("店舗が 1 つのときの 3 行目: %q", got)
	}
}

// T-280
func TestWorkbookOtherSheets(t *testing.T) {
	file := openWorkbook(t, excelReport())
	for sheet, cells := range map[string]map[string]string{
		"月別":    {"A1": "月", "B1": "売上（円）", "C1": "前の年の同じ月（円）", "A3": "2026-11", "B3": "2700", "C3": "600"},
		"時間帯別":  {"A1": "時", "B1": "売上（円）", "A2": "8", "B2": "50", "A3": "9", "B3": "300"},
		"商品":    {"A1": "順位", "B1": "商品", "C1": "カテゴリ", "D1": "売上（円）", "A2": "1", "B2": "牛乳 1L", "C2": "飲料", "D2": "1500", "G2": "A", "H2": "1", "I2": "4"},
		"カテゴリ別": {"A1": "カテゴリ", "B1": "売上（円）", "C1": "割合", "A2": "飲料", "B2": "1500", "A3": "食品", "B3": "300"},
		"在庫":    {"A1": "店舗", "B1": "月末の在庫（個）", "A2": "新宿店", "B2": "5", "C2": "10", "D2": "5", "A4": "合計", "B4": "11"},
		"会員の来店": {"A1": "店舗", "B1": "来店（回）", "A2": "新宿店", "B2": "6", "C2": "3", "A4": "合計", "B4": "10"},
	} {
		for ref, want := range cells {
			if got := cell(t, file, sheet, ref); got != want {
				t.Errorf("%s %s: %q（期待は %q）", sheet, ref, got, want)
			}
		}
	}
}

// T-280: 割り算の列は、足してから割った値
func TestWorkbookRatios(t *testing.T) {
	file := openWorkbook(t, excelReport())
	for _, c := range []struct {
		sheet, ref string
		want       float64
	}{
		{"売上", "F2", 900.0 / 2700},     // 割合
		{"在庫", "E2", 0.25},             // 欠品率 1 ÷ 4
		{"在庫", "F2", 5.0 / 15},         // 在庫回転率: 販売数 5 ÷ 平均在庫（30 ÷ 2）
		{"在庫", "E4", 2.0 / 6},          // 合計の欠品率は、足してから割る
		{"会員の来店", "D2", 2.0 / 3},       // リピート率
		{"会員の来店", "E2", 450.0 / 6},     // 1 回あたりの購入額
		{"会員の来店", "F2", 450.0 / 900},   // 会員の売上の割合
		{"カテゴリ別", "C2", 1500.0 / 1800}, // 割合
	} {
		if got := number(t, file, c.sheet, c.ref); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%s %s: %v（期待は %v）", c.sheet, c.ref, got, c.want)
		}
	}
}

// T-280: 空の結果でも、ファイルは作れる
func TestWorkbookOfNothing(t *testing.T) {
	if _, err := monthlyWorkbook(analytics.MonthlyReport{}); err != nil {
		t.Error(err)
	}
}
