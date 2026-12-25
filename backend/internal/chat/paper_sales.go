package chat

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

/* ---------- 売上 ---------- */

var dimensionNames = map[analytics.Dimension]string{
	analytics.Month: "月", analytics.Store: "店舗", analytics.Hour: "時間帯",
	analytics.Region: "地域", analytics.Category: "カテゴリ", analytics.Product: "商品",
}

func cellOf(row analytics.Row, dimension analytics.Dimension) string {
	switch dimension {
	case analytics.Month:
		return row.Month
	case analytics.Store:
		return row.StoreName
	case analytics.Hour:
		return strconv.Itoa(row.Hour) + " 時"
	case analytics.Region:
		return row.RegionName
	case analytics.Category:
		return row.CategoryName
	default:
		return row.ProductName
	}
}

// largest は、行が limit より多ければ、値の大きい limit 行を、もとの並びのまま返す。
func largest[T any](rows []T, limit int, value func(T) float64) []T {
	if len(rows) <= limit {
		return rows
	}
	order := make([]int, len(rows))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(value(rows[b]), value(rows[a])) })
	kept := order[:limit]
	slices.Sort(kept)
	picked := make([]T, len(kept))
	for i, index := range kept {
		picked[i] = rows[index]
	}
	return picked
}

// barChart は、系列が 1 つの横棒グラフを、行の並びのまま作る。point は、行の名前と値（ない所は nil）。行がなければ nil。
func barChart[T any](title, unit, series string, rows []T, point func(T) (string, *float64)) *PaperChart {
	if len(rows) == 0 {
		return nil
	}
	chart := &PaperChart{Type: ChartBar, Title: title, Unit: unit}
	bars := PaperSeries{Name: series}
	for _, row := range rows {
		label, value := point(row)
		chart.Labels = append(chart.Labels, label)
		bars.Values = append(bars.Values, value)
	}
	chart.Series = []PaperSeries{bars}
	return chart
}

func cutNote(total, shown int, what string) string {
	if total <= shown {
		return ""
	}
	return fmt.Sprintf("全 %d 行のうち、%s %d 行。全部は、答えの表から CSV で保存できます。", total, what, shown)
}

func (s *Service) salesPaper(ctx context.Context, paper *Paper, result analytics.Result, data DataPeriod) error {
	columns := make([]PaperColumn, 0, len(result.GroupBy)+3)
	for _, dimension := range result.GroupBy {
		columns = append(columns, PaperColumn{Label: dimensionNames[dimension]})
	}
	columns = append(columns, PaperColumn{Label: "売上（円）", Numeric: true})
	if result.Compare != "" {
		columns = append(columns, PaperColumn{Label: "比べる期間（円）", Numeric: true}, PaperColumn{Label: comparisonLabels[result.Compare], Numeric: true})
	}
	shown := largest(result.Rows, PaperTableRows, func(row analytics.Row) float64 { return float64(row.SalesAmount) })
	paper.Table = PaperTable{Columns: columns, Note: cutNote(len(result.Rows), len(shown), "売上の大きい")}
	var total int64
	for _, row := range result.Rows {
		total += row.SalesAmount
	}
	for _, row := range shown {
		cells := make([]string, 0, len(columns))
		for _, dimension := range result.GroupBy {
			cells = append(cells, cellOf(row, dimension))
		}
		cells = append(cells, amount(row.SalesAmount))
		if result.Compare != "" {
			before, ratio := "—", "—"
			if row.CompareAmount != nil {
				before = amount(*row.CompareAmount)
			}
			if row.Ratio != nil {
				ratio = percent(*row.Ratio, 1)
			}
			cells = append(cells, before, ratio)
		}
		paper.Table.Rows = append(paper.Table.Rows, cells)
	}
	paper.Chart = salesChart(result)

	sections, change, err := s.salesSections(ctx, result.From, result.To, result.Filter, data)
	if err != nil {
		return err
	}
	paper.Analysis = sections
	paper.Summary = "期間の売上は " + yen(total)
	if change != nil {
		paper.Summary += "で、" + againstLastYear(*change)
	}
	paper.Summary += "。"
	return nil
}

// salesChart は、切り口が 1 つのときのグラフ。月と時間帯は折れ線、ほかは売上の大きい順の横棒（10 本まで）。
func salesChart(result analytics.Result) *PaperChart {
	if len(result.GroupBy) != 1 || len(result.Rows) == 0 {
		return nil
	}
	dimension := result.GroupBy[0]
	chart := &PaperChart{Type: ChartLine, Title: dimensionLabels[dimension] + "の売上", Unit: "円"}
	rows := result.Rows
	if dimension != analytics.Month && dimension != analytics.Hour {
		chart.Type = ChartBar
		rows = slices.Clone(result.Rows)
		slices.SortStableFunc(rows, func(a, b analytics.Row) int { return cmp.Compare(b.SalesAmount, a.SalesAmount) })
		rows = rows[:min(len(rows), PaperTableRows)]
	}
	now := PaperSeries{Name: "売上"}
	before := PaperSeries{Name: "比べる期間", Dashed: true}
	for _, row := range rows {
		chart.Labels = append(chart.Labels, cellOf(row, dimension))
		now.Values = append(now.Values, value(float64(row.SalesAmount)))
		before.Values = append(before.Values, optional(row.CompareAmount))
	}
	chart.Series = []PaperSeries{now}
	if result.Compare != "" {
		chart.Series = append(chart.Series, before)
	}
	return chart
}

func (s *Service) rankingPaper(ctx context.Context, paper *Paper, ranking analytics.Ranking, data DataPeriod) error {
	half := PaperTableRows / 2
	paper.Table = PaperTable{Columns: []PaperColumn{{Label: "区分"}, {Label: "商品"}, {Label: "売上（円）", Numeric: true}}}
	for i, product := range ranking.Top[:min(len(ranking.Top), half)] {
		paper.Table.Rows = append(paper.Table.Rows, []string{fmt.Sprintf("多い順 %d", i+1), product.ProductName, amount(product.SalesAmount)})
	}
	for i, product := range ranking.Bottom[:min(len(ranking.Bottom), half)] {
		paper.Table.Rows = append(paper.Table.Rows, []string{fmt.Sprintf("少ない順 %d", i+1), product.ProductName, amount(product.SalesAmount)})
	}
	if len(ranking.Top) > half || len(ranking.Bottom) > half {
		paper.Table.Note = fmt.Sprintf("多い順と少ない順を %d 件ずつ。全部は、答えの表から CSV で保存できます。", half)
	}
	if len(ranking.Top) > 0 {
		paper.Chart = barChart("売れ筋（売上の多い順）", "円", "売上", ranking.Top[:min(len(ranking.Top), PaperTableRows)],
			func(product analytics.RankedProduct) (string, *float64) {
				return product.ProductName, value(float64(product.SalesAmount))
			})
		best := ranking.Top[0]
		paper.Summary = fmt.Sprintf("いちばん売れたのは%s（%s）", best.ProductName, yen(best.SalesAmount))
		if len(ranking.Bottom) > 0 {
			worst := ranking.Bottom[0]
			paper.Summary += fmt.Sprintf("、いちばん売れなかったのは%s（%s）", worst.ProductName, yen(worst.SalesAmount))
		}
		paper.Summary += "。"
	}
	sections, _, err := s.salesSections(ctx, ranking.From, ranking.To, nil, data)
	paper.Analysis = sections
	return err
}

// salesSections は、売上の中の欄: 前年の同じ期間との差と、店舗別（店長には出さない）・カテゴリ別の内訳。
// filter があれば、その商品の売上だけで作り、カテゴリ別の代わりに商品別の内訳を出す（1 商品なら出さない）。
// change は、今期 ÷ 前年。比べられなければ nil。
func (s *Service) salesSections(ctx context.Context, from, to time.Time, filter *analytics.ProductFilter, data DataPeriod) ([]PaperSection, *float64, error) {
	beforeFrom, beforeTo := analytics.PeriodMonthsAgo(from, to, 12)
	diff := PaperSection{Title: "前年の同じ期間との差"}
	if beforeFrom.Before(data.First) {
		diff.Note = fmt.Sprintf("前年の同じ期間（%s）は、データがある期間の外です（データは %s から）。",
			span(beforeFrom, beforeTo), data.First.Format(time.DateOnly))
		return []PaperSection{diff}, nil, nil
	}
	var chosen []int
	if filter != nil {
		for _, product := range filter.Products {
			chosen = append(chosen, product.ID)
		}
	}
	total := func(dimension analytics.Dimension, from, to time.Time) ([]analytics.Row, error) {
		result, err := s.sales.Total(ctx, analytics.Query{GroupBy: []analytics.Dimension{dimension}, From: &from, To: &to, ProductIDs: chosen})
		return result.Rows, err
	}
	nowStores, err := total(analytics.Store, from, to)
	if err != nil {
		return nil, nil, err
	}
	beforeStores, err := total(analytics.Store, beforeFrom, beforeTo)
	if err != nil {
		return nil, nil, err
	}
	sum := func(rows []analytics.Row) (total int64) {
		for _, row := range rows {
			total += row.SalesAmount
		}
		return total
	}
	now, before := sum(nowStores), sum(beforeStores)
	diff.Facts = []PaperFact{{Term: "今期", Text: yen(now)}, {Term: "前年", Text: yen(before)}, {Term: "差", Text: signedYen(now - before)}}
	var change *float64
	if before > 0 {
		ratio := float64(now) / float64(before)
		change = &ratio
		diff.Facts[2].Text += "（" + growth(ratio) + "）"
	}
	diff.Note = "前年の同じ期間は " + span(beforeFrom, beforeTo) + "。"
	sections := []PaperSection{diff}

	name := func(row analytics.Row) string { return row.StoreName }
	if _, limited := access.Limited(ctx); !limited {
		sections = append(sections, breakdown("店舗別の内訳（前年との差の大きい順に 5 つ）", "店舗", nowStores, beforeStores, name))
	}
	if len(chosen) == 1 {
		return sections, change, nil
	}
	dimension := analytics.Category
	if len(chosen) > 1 {
		dimension = analytics.Product
	}
	nowParts, err := total(dimension, from, to)
	if err != nil {
		return nil, nil, err
	}
	beforeParts, err := total(dimension, beforeFrom, beforeTo)
	if err != nil {
		return nil, nil, err
	}
	sections = append(sections, breakdown(dimensionLabels[dimension]+"の内訳（前年との差の大きい順に 5 つ）", dimensionNames[dimension],
		nowParts, beforeParts, func(row analytics.Row) string { return cellOf(row, dimension) }))
	return sections, change, nil
}

// breakdown は、名前ごとの今期・前年・差を、差の大きい順（絶対値）に 5 つ並べる。
func breakdown(title, label string, now, before []analytics.Row, name func(analytics.Row) string) PaperSection {
	type item struct {
		name        string
		now, before int64
	}
	var items []item
	index := map[string]int{}
	add := func(rows []analytics.Row, isNow bool) {
		for _, row := range rows {
			key := name(row)
			i, ok := index[key]
			if !ok {
				i = len(items)
				index[key] = i
				items = append(items, item{name: key})
			}
			if isNow {
				items[i].now += row.SalesAmount
			} else {
				items[i].before += row.SalesAmount
			}
		}
	}
	add(now, true)
	add(before, false)
	slices.SortStableFunc(items, func(a, b item) int {
		return cmp.Compare(absolute(b.now-b.before), absolute(a.now-a.before))
	})
	section := PaperSection{Title: title, Table: PaperTable{Columns: []PaperColumn{
		{Label: label}, {Label: "今期（円）", Numeric: true}, {Label: "前年（円）", Numeric: true}, {Label: "差（円）", Numeric: true}}}}
	for _, it := range items[:min(len(items), PaperBreakdownRows)] {
		section.Table.Rows = append(section.Table.Rows, []string{it.name, amount(it.now), amount(it.before), signed(it.now - it.before)})
	}
	return section
}
