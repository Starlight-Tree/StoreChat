package http

import (
	"fmt"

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

// sheet は、1 枚のシート。1 行目は見出し、2 行目からデータ。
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
func newSheet(file *excelize.File, name string, first bool, columns []column, styles map[string]int) (*sheet, error) {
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
	titles := make([]any, len(columns))
	for i, c := range columns {
		titles[i] = c.title
	}
	if err := s.put(titles...); err != nil {
		return nil, err
	}
	last, err := excelize.CoordinatesToCellName(len(columns), 1)
	if err != nil {
		return nil, err
	}
	if err := file.SetCellStyle(name, "A1", last, styles["header"]); err != nil {
		return nil, err
	}
	if err := file.SetPanes(name, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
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

// monthlyWorkbook は、集計のページと同じ数を、Excel のファイル（.xlsx）にする。
// シートは、売上・月別・時間帯別・商品・カテゴリ別・在庫・会員の来店。商品は、上位 10 件でなく全部。
func monthlyWorkbook(report analytics.MonthlyReport) ([]byte, error) {
	file := excelize.NewFile()
	defer func() { _ = file.Close() }()
	styles, err := workbookStyles(file)
	if err != nil {
		return nil, err
	}
	summary := analytics.Summarize(report.Products)
	var allSales int64
	for _, product := range report.Products {
		allSales += product.Sales
	}

	// 店舗ごとの表（売上・在庫・会員の来店）は、店舗の行と、店舗が 2 つ以上のときの合計の行
	storeSheet := func(name string, first bool, columns []column, row func(label string, figures analytics.Figures) []any) error {
		s, err := newSheet(file, name, first, columns, styles)
		if err != nil {
			return err
		}
		for _, store := range report.Stores {
			if err := s.put(row(store.StoreName, store.Figures)...); err != nil {
				return err
			}
		}
		if len(report.Stores) > 1 {
			return s.put(row("合計", report.Total)...)
		}
		return nil
	}
	if err := storeSheet("売上", true,
		[]column{{"店舗", ""}, {"売上（円）", formatInt}, {"前年比", formatRate}, {"客数（人）", formatInt}, {"客単価（円）", formatInt}, {"割合", formatRate}},
		func(label string, f analytics.Figures) []any {
			return []any{label, f.Sales, f.SalesGrowth(), f.Customers, f.SpendPerCustomer(), analytics.Ratio(f.Sales, report.Total.Sales)}
		}); err != nil {
		return nil, err
	}

	trend, err := newSheet(file, "月別", false,
		[]column{{"月", ""}, {"売上（円）", formatInt}, {"前の年の同じ月（円）", formatInt}, {"前年比", formatRate}}, styles)
	if err != nil {
		return nil, err
	}
	for _, point := range report.Trend {
		var before, growth any
		if point.SalesLastYear != nil {
			before, growth = *point.SalesLastYear, analytics.Ratio(point.Sales, *point.SalesLastYear)
		}
		if err := trend.put(point.Month.Format(httpkit.MonthLayout), point.Sales, before, growth); err != nil {
			return nil, err
		}
	}

	hours, err := newSheet(file, "時間帯別", false, []column{{"時", ""}, {"売上（円）", formatInt}}, styles)
	if err != nil {
		return nil, err
	}
	for _, hour := range report.Hours {
		if err := hours.put(hour.Hour, hour.Sales); err != nil {
			return nil, err
		}
	}

	products, err := newSheet(file, "商品", false,
		[]column{{"順位", ""}, {"商品", ""}, {"カテゴリ", ""}, {"売上（円）", formatInt}, {"販売数（個）", formatInt}, {"累計の割合", formatRate},
			{"ランク", ""}, {"欠品（日）", formatInt}, {"のべ日数", formatInt}}, styles)
	if err != nil {
		return nil, err
	}
	for _, product := range report.Products {
		if err := products.put(product.Rank, product.ProductName, product.CategoryName, product.Sales, product.Units,
			analytics.Ratio(product.CumulativeSales, allSales), product.Class, product.StockoutDays, product.ItemDays); err != nil {
			return nil, err
		}
	}

	categories, err := newSheet(file, "カテゴリ別", false, []column{{"カテゴリ", ""}, {"売上（円）", formatInt}, {"割合", formatRate}}, styles)
	if err != nil {
		return nil, err
	}
	for _, category := range summary.Categories {
		if err := categories.put(category.CategoryName, category.Sales, analytics.Ratio(category.Sales, allSales)); err != nil {
			return nil, err
		}
	}

	if err := storeSheet("在庫", false,
		[]column{{"店舗", ""}, {"月末の在庫（個）", formatInt}, {"入荷（個）", formatInt}, {"販売数（個）", formatInt}, {"欠品率", formatRate}, {"在庫回転率（回）", formatDecial}},
		func(label string, f analytics.Figures) []any {
			return []any{label, f.MonthEndStock, f.Received, f.Units, f.StockoutRate(), f.Turnover()}
		}); err != nil {
		return nil, err
	}
	if err := storeSheet("会員の来店", false,
		[]column{{"店舗", ""}, {"来店（回）", formatInt}, {"来店した会員（人）", formatInt}, {"リピート率", formatRate}, {"1 回あたりの購入額（円）", formatInt}, {"会員の売上の割合", formatRate}},
		func(label string, f analytics.Figures) []any {
			return []any{label, f.Visits, f.VisitingMembers, f.RepeatRate(), f.AmountPerVisit(), f.MemberShare()}
		}); err != nil {
		return nil, err
	}

	buffer, err := file.WriteToBuffer()
	if err != nil {
		return nil, fmt.Errorf("Excel のファイルを作れません: %w", err)
	}
	return buffer.Bytes(), nil
}
