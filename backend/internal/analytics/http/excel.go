package http

import (
	"fmt"
	"time"

	"github.com/xuri/excelize/v2"

	"storechat/internal/analytics"
	"storechat/internal/httpkit"
)

// 列の表示の形
const (
	formatNone   = ""
	formatInt    = "int"   // 桁区切り
	formatRate   = "rate"  // 0.0%
	formatDecial = "ratio" // 小さい数（回転率）。0.0
)

type column struct {
	title  string
	format string
}

// sheet は、1 枚のシート。1 行目は見出し、2 行目からデータ。注記があれば、その下に見出しとデータが続く。
type sheet struct {
	file *excelize.File
	name string
	row  int
}

// put は、1 行を書く。nil と、値のない割り算（*float64 の nil）は、空のセルにする。
func (s *sheet) put(values ...any) error {
	s.row++
	for i, value := range values {
		if pointer, ok := value.(*float64); ok {
			if pointer == nil {
				continue
			}
			value = *pointer
		}
		if value == nil {
			continue
		}
		ref, err := excelize.CoordinatesToCellName(i+1, s.row)
		if err != nil {
			return err
		}
		if err := s.file.SetCellValue(s.name, ref, value); err != nil {
			return err
		}
	}
	return nil
}

// newSheet は、見出しと列の形を付けたシートを作る。最初のシートは、最初から入っている「Sheet1」の名前を替える。
// note が空でなければ、見出しの上に 1 行で書く。
func newSheet(file *excelize.File, name string, first bool, note string, columns []column, styles map[string]int) (*sheet, error) {
	if first {
		if err := file.SetSheetName("Sheet1", name); err != nil {
			return nil, err
		}
	} else if _, err := file.NewSheet(name); err != nil {
		return nil, err
	}
	s := &sheet{file: file, name: name}
	for i, c := range columns {
		letter, err := excelize.ColumnNumberToName(i + 1)
		if err != nil {
			return nil, err
		}
		width := 16.0
		if i == 0 {
			width = 22
		}
		if err := file.SetColWidth(name, letter, letter, width); err != nil {
			return nil, err
		}
		if style, ok := styles[c.format]; ok && c.format != formatNone {
			if err := file.SetColStyle(name, letter, style); err != nil {
				return nil, err
			}
		}
	}
	if note != "" {
		if err := s.put(note); err != nil {
			return nil, err
		}
	}
	titles := make([]any, len(columns))
	for i, c := range columns {
		titles[i] = c.title
	}
	if err := s.put(titles...); err != nil {
		return nil, err
	}
	// 見出しの行（注記があれば 2 行目）に色を付け、そこまでを固定する
	last, err := excelize.CoordinatesToCellName(len(columns), s.row)
	if err != nil {
		return nil, err
	}
	if err := file.SetCellStyle(name, fmt.Sprintf("A%d", s.row), last, styles["header"]); err != nil {
		return nil, err
	}
	if err := file.SetPanes(name, &excelize.Panes{Freeze: true, YSplit: s.row, TopLeftCell: fmt.Sprintf("A%d", s.row+1), ActivePane: "bottomLeft"}); err != nil {
		return nil, err
	}
	return s, nil
}

func workbookStyles(file *excelize.File) (map[string]int, error) {
	styles := map[string]int{}
	numbers := map[string]string{formatInt: "#,##0", formatRate: "0.0%", formatDecial: "0.0"}
	for name, format := range numbers {
		id, err := file.NewStyle(&excelize.Style{CustomNumFmt: &format})
		if err != nil {
			return nil, err
		}
		styles[name] = id
	}
	header, err := file.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"#EEF0F3"}},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	if err != nil {
		return nil, err
	}
	styles["header"] = header
	return styles, nil
}

// workbook は、月次の Excel を組むあいだの、ファイル・列の形・集計。シートは、1 枚ずつのメソッドが書く。
type workbook struct {
	file     *excelize.File
	styles   map[string]int
	report   analytics.MonthlyReport
	allSales int64 // 全商品の売上の合計（商品とカテゴリ別の割合の分母）
}

// monthlyWorkbook は、集計のページと同じ数を、Excel のファイル（.xlsx）にする。
// シートは、売上・月別・時間帯別・商品・カテゴリ別・在庫・会員の来店。商品は、上位 10 件でなく全部。
func monthlyWorkbook(report analytics.MonthlyReport) ([]byte, error) {
	file := excelize.NewFile()
	defer func() { _ = file.Close() }()
	styles, err := workbookStyles(file)
	if err != nil {
		return nil, err
	}
	w := &workbook{file: file, styles: styles, report: report}
	for _, product := range report.Products {
		w.allSales += product.Sales
	}
	// シートは、この順に並ぶ
	for _, write := range []func() error{w.salesSheet, w.trendSheet, w.hoursSheet, w.productsSheet, w.categoriesSheet, w.stockSheet, w.membersSheet} {
		if err := write(); err != nil {
			return nil, err
		}
	}

	buffer, err := file.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("Excel のファイルを作れません: %w", err)
	}
	return buffer.Bytes(), nil
}

// comparedPeriod は、前の年と比べるシートの注記。データが月の途中までの月だけで、そろった月は空（docs/adr/0088-month-to-date.md）。
func (w *workbook) comparedPeriod() string {
	if !w.report.Partial() {
		return ""
	}
	return fmt.Sprintf("%s は、%s〜%s の数。前年比は、%s〜%s と比べた値", w.report.Month.Format(httpkit.MonthLayout),
		w.report.From.Format(time.DateOnly), w.report.To.Format(time.DateOnly),
		w.report.CompareFrom.Format(time.DateOnly), w.report.CompareTo.Format(time.DateOnly))
}

// storeSheet は、店舗ごとの表（売上・在庫・会員の来店）。店舗の行と、店舗が 2 つ以上のときの合計の行。
func (w *workbook) storeSheet(name string, first bool, note string, columns []column, row func(label string, figures analytics.Figures) []any) error {
	s, err := newSheet(w.file, name, first, note, columns, w.styles)
	if err != nil {
		return err
	}
	for _, store := range w.report.Stores {
		if err := s.put(row(store.StoreName, store.Figures)...); err != nil {
			return err
		}
	}
	if len(w.report.Stores) > 1 {
		return s.put(row("合計", w.report.Total)...)
	}
	return nil
}

func (w *workbook) salesSheet() error {
	return w.storeSheet("売上", true, w.comparedPeriod(),
		[]column{{"店舗", ""}, {"売上（円）", formatInt}, {"前年比", formatRate}, {"客数（人）", formatInt}, {"客単価（円）", formatInt}, {"割合", formatRate}},
		func(label string, f analytics.Figures) []any {
			return []any{label, f.Sales, f.SalesGrowth(), f.Customers, f.SpendPerCustomer(), analytics.Ratio(f.Sales, w.report.Total.Sales)}
		})
}

func (w *workbook) trendSheet() error {
	compared := "前年の同じ月（円）"
	if w.report.Partial() {
		compared = "前年の同じ期間（円）"
	}
	trend, err := newSheet(w.file, "月別", false, w.comparedPeriod(),
		[]column{{"月", ""}, {"売上（円）", formatInt}, {compared, formatInt}, {"前年比", formatRate}}, w.styles)
	if err != nil {
		return err
	}
	for _, point := range w.report.Trend {
		var before, growth any
		if point.SalesLastYear != nil {
			before, growth = *point.SalesLastYear, analytics.Ratio(point.Sales, *point.SalesLastYear)
		}
		if err := trend.put(point.Month.Format(httpkit.MonthLayout), point.Sales, before, growth); err != nil {
			return err
		}
	}
	return nil
}

func (w *workbook) hoursSheet() error {
	hours, err := newSheet(w.file, "時間帯別", false, "", []column{{"時", ""}, {"売上（円）", formatInt}}, w.styles)
	if err != nil {
		return err
	}
	for _, hour := range w.report.Hours {
		if err := hours.put(hour.Hour, hour.Sales); err != nil {
			return err
		}
	}
	return nil
}

func (w *workbook) productsSheet() error {
	products, err := newSheet(w.file, "商品", false, "",
		[]column{{"順位", ""}, {"商品", ""}, {"カテゴリ", ""}, {"売上（円）", formatInt}, {"販売数（個）", formatInt}, {"累計の割合", formatRate},
			{"ランク", ""}, {"欠品（日）", formatInt}, {"のべ日数", formatInt}}, w.styles)
	if err != nil {
		return err
	}
	for _, product := range w.report.Products {
		if err := products.put(product.Rank, product.ProductName, product.CategoryName, product.Sales, product.Units,
			analytics.Ratio(product.CumulativeSales, w.allSales), product.Class, product.StockoutDays, product.ItemDays); err != nil {
			return err
		}
	}
	return nil
}

func (w *workbook) categoriesSheet() error {
	categories, err := newSheet(w.file, "カテゴリ別", false, "", []column{{"カテゴリ", ""}, {"売上（円）", formatInt}, {"割合", formatRate}}, w.styles)
	if err != nil {
		return err
	}
	for _, category := range analytics.Summarize(w.report.Products).Categories {
		if err := categories.put(category.CategoryName, category.Sales, analytics.Ratio(category.Sales, w.allSales)); err != nil {
			return err
		}
	}
	return nil
}

func (w *workbook) stockSheet() error {
	return w.storeSheet("在庫", false, "",
		[]column{{"店舗", ""}, {"月末の在庫（個）", formatInt}, {"入荷（個）", formatInt}, {"販売数（個）", formatInt}, {"欠品率", formatRate}, {"在庫回転率（回）", formatDecial}},
		func(label string, f analytics.Figures) []any {
			return []any{label, f.MonthEndStock, f.Received, f.Units, f.StockoutRate(), f.Turnover()}
		})
}

func (w *workbook) membersSheet() error {
	return w.storeSheet("会員の来店", false, "",
		[]column{{"店舗", ""}, {"来店（回）", formatInt}, {"来店した会員（人）", formatInt}, {"リピート率", formatRate}, {"1 回あたりの購入額（円）", formatInt}, {"会員の売上の割合", formatRate}},
		func(label string, f analytics.Figures) []any {
			return []any{label, f.Visits, f.VisitingMembers, f.RepeatRate(), f.AmountPerVisit(), f.MemberShare()}
		})
}
