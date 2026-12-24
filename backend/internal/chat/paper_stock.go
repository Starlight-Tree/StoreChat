package chat

import (
	"context"
	"errors"
	"fmt"
	"time"

	"storechat/internal/analytics"
)

/* ---------- 在庫・欠品 ---------- */

func inventoryPaper(paper *Paper, report analytics.InventoryReport) {
	paper.Table = PaperTable{Columns: []PaperColumn{{Label: "店舗"}, {Label: "販売数", Numeric: true}, {Label: "平均在庫", Numeric: true},
		{Label: "回転率（回）", Numeric: true}, {Label: "販売率", Numeric: true}}}
	shown := largest(report.Rows, PaperTableRows, func(row analytics.StoreInventory) float64 { return float64(row.UnitsSold) })
	paper.Table.Note = cutNote(len(report.Rows), len(shown), "販売数の多い")
	chart := &PaperChart{Type: ChartBar, Title: "店舗別の回転率", Unit: "回"}
	series := PaperSeries{Name: "回転率"}
	type ranked struct {
		name  string
		value float64
	}
	var high, low *ranked
	for _, row := range shown {
		paper.Table.Rows = append(paper.Table.Rows, []string{row.StoreName, amount(row.UnitsSold), decimal(row.AvgStock, 1),
			optionalDecimal(row.Turnover, 2), optionalPercent(row.SellThrough)})
		chart.Labels = append(chart.Labels, row.StoreName)
		series.Values = append(series.Values, row.Turnover)
		if row.Turnover != nil {
			item := ranked{row.StoreName, *row.Turnover}
			if high == nil || item.value > high.value {
				high = &item
			}
			if low == nil || item.value < low.value {
				low = &item
			}
		}
	}
	chart.Series = []PaperSeries{series}
	if len(chart.Labels) > 0 {
		paper.Chart = chart
	}
	switch {
	case high != nil && low != nil && high.name != low.name:
		paper.Summary = fmt.Sprintf("回転率がいちばん高いのは%s（%s 回）、いちばん低いのは%s（%s 回）。",
			high.name, decimal(high.value, 2), low.name, decimal(low.value, 2))
	case high != nil:
		paper.Summary = fmt.Sprintf("%sの回転率は %s 回。", high.name, decimal(high.value, 2))
	}
}

func stockoutPaper(paper *Paper, report analytics.StockoutReport) {
	paper.Table = PaperTable{Columns: []PaperColumn{{Label: "商品"}, {Label: "欠品の日数", Numeric: true}}}
	rows := report.Rows[:min(len(report.Rows), PaperTableRows)]
	paper.Table.Note = cutNote(len(report.Rows), len(rows), "日数の多い")
	chart := &PaperChart{Type: ChartBar, Title: "欠品の多い商品", Unit: "日"}
	series := PaperSeries{Name: "欠品の日数"}
	for _, row := range rows {
		paper.Table.Rows = append(paper.Table.Rows, []string{row.ProductName, amount(int64(row.Days))})
		chart.Labels = append(chart.Labels, row.ProductName)
		series.Values = append(series.Values, value(float64(row.Days)))
	}
	chart.Series = []PaperSeries{series}
	if len(rows) > 0 {
		paper.Chart = chart
		paper.Summary = fmt.Sprintf("欠品がいちばん多いのは%s（%s 日）。", rows[0].ProductName, amount(int64(rows[0].Days)))
	} else {
		paper.Summary = "この月に欠品した商品は、ありません。"
	}
}

// stockSections は、在庫と予測の中の欄: 欠品の見込み（不足の多い順に 5 つ。ADR-0052）と発注点（失う売上の多い順に 5 つ。ADR-0053）。
// store を指定すると、その店舗だけ。店長は、担当の店舗だけ。
func (s *Service) stockSections(ctx context.Context, store *int) ([]PaperSection, error) {
	outlook := PaperSection{Title: "欠品の見込み（不足の多い順に 5 つ）"}
	reorder := PaperSection{Title: "発注点（欠品で失う売上の多い順に 5 つ）"}
	const unavailable = "予測を作った日と、在庫の最後の日がそろわないため、出せません。"
	found, err := s.sales.Outlook(ctx, store)
	switch {
	case errors.Is(err, analytics.ErrNoOutlook):
		outlook.Note, reorder.Note = unavailable, unavailable
		return []PaperSection{outlook, reorder}, nil
	case err != nil:
		return nil, err
	}
	outlook.Facts = []PaperFact{{Term: "在庫の日", Text: found.AsOf.Format(time.DateOnly)}, {Term: "全部の件数", Text: fmt.Sprintf("%d 件", found.Total)}}
	outlook.Table.Columns = []PaperColumn{{Label: "店舗"}, {Label: "商品"}, {Label: "今の在庫", Numeric: true},
		{Label: "次の入庫"}, {Label: "足りない数", Numeric: true}}
	for _, row := range found.Rows[:min(len(found.Rows), PaperBreakdownRows)] {
		outlook.Table.Rows = append(outlook.Table.Rows, []string{row.StoreName, row.ProductName, amount(int64(row.Stock)),
			row.NextDelivery.Format(time.DateOnly), amount(int64(row.Shortage))})
	}
	if found.Total == 0 {
		outlook.Table = PaperTable{Note: "次の入庫までに切れる見込みの商品は、ありません。"}
	}
	points, err := s.sales.ReorderPoints(ctx, store)
	switch {
	case errors.Is(err, analytics.ErrNoOutlook):
		reorder.Note = unavailable
		return []PaperSection{outlook, reorder}, nil
	case err != nil:
		return nil, err
	}
	reorder.Facts = []PaperFact{{Term: "全部の件数", Text: fmt.Sprintf("%d 件", points.Total)}}
	reorder.Table.Columns = []PaperColumn{{Label: "店舗"}, {Label: "商品"}, {Label: "今の在庫", Numeric: true},
		{Label: "発注点", Numeric: true}, {Label: "不足の目安", Numeric: true}, {Label: "失う売上の見込み（円）", Numeric: true}}
	for _, row := range points.Rows[:min(len(points.Rows), PaperBreakdownRows)] {
		reorder.Table.Rows = append(reorder.Table.Rows, []string{row.StoreName, row.ProductName, amount(int64(row.Stock)),
			decimal(row.ReorderPoint, 1), amount(int64(row.Shortfall)), amount(int64(row.LostSales))})
	}
	if points.Total == 0 {
		reorder.Table = PaperTable{Note: "発注点を下回る商品は、ありません。"}
	}
	reorder.Note = "発注点は、次に発注できる入庫の前の日までに、多めに売れたときの数。今の在庫と発注済みの数の合計と比べる。発注の数は決めない。"
	return []PaperSection{outlook, reorder}, nil
}
