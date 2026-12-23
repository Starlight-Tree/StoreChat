package chat

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"slices"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

/* ---------- 客単価・リピート ---------- */

func (s *Service) spendPaper(ctx context.Context, paper *Paper, report analytics.SpendReport, data DataPeriod) error {
	paper.Table = PaperTable{Columns: []PaperColumn{{Label: "店舗"}, {Label: "客数", Numeric: true}, {Label: "売上（円）", Numeric: true},
		{Label: "客単価（円）", Numeric: true}}}
	shown := largest(report.Rows, PaperTableRows, func(row analytics.StoreSpend) float64 { return float64(row.SalesAmount) })
	paper.Table.Note = cutNote(len(report.Rows), len(shown), "売上の大きい")
	chart := &PaperChart{Type: ChartBar, Title: "店舗別の客単価", Unit: "円"}
	series := PaperSeries{Name: "客単価"}
	for _, row := range shown {
		paper.Table.Rows = append(paper.Table.Rows, []string{row.StoreName, amount(row.Customers), amount(row.SalesAmount), optionalRounded(row.AvgSpend)})
		chart.Labels = append(chart.Labels, row.StoreName)
		series.Values = append(series.Values, row.AvgSpend)
	}
	chart.Series = []PaperSeries{series}
	if len(shown) > 0 {
		paper.Chart = chart
	}
	now, nowOK := overallSpend(report.Rows)

	diff := PaperSection{Title: "前年の同じ月との差"}
	beforeMonth := report.Month.AddDate(-1, 0, 0)
	var change *float64
	if beforeMonth.AddDate(0, 1, -1).Before(data.First) {
		diff.Note = fmt.Sprintf("前年の同じ月（%s）は、データがある期間の外です。", beforeMonth.Format(monthText))
		paper.Analysis = []PaperSection{diff}
	} else {
		before, err := s.sales.Spend(ctx, &beforeMonth)
		if err != nil {
			return err
		}
		then, thenOK := overallSpend(before.Rows)
		if nowOK && thenOK {
			ratio := now / then
			change = &ratio
			diff.Facts = []PaperFact{{Term: "今月", Text: rounded(now) + " 円"}, {Term: "前年の同じ月", Text: rounded(then) + " 円"},
				{Term: "差", Text: signedRounded(now-then) + " 円（" + growth(ratio) + "）"}}
		} else {
			diff.Note = "客数のデータがない月があり、比べられません。"
		}
		paper.Analysis = []PaperSection{diff}
		if _, limited := access.Limited(ctx); !limited {
			paper.Analysis = append(paper.Analysis, spendBreakdown(report.Rows, before.Rows))
		}
	}
	if nowOK {
		paper.Summary = "全店舗の客単価は " + rounded(now) + " 円"
		if _, limited := access.Limited(ctx); limited {
			paper.Summary = "客単価は " + rounded(now) + " 円"
		}
		if change != nil {
			paper.Summary += "で、" + againstLastYear(*change)
		}
		paper.Summary += "。"
	}
	return nil
}

// overallSpend は、全店舗の客単価（売上の合計 ÷ 客数の合計）。客がいなければ false。
func overallSpend(rows []analytics.StoreSpend) (float64, bool) {
	var sales, customers int64
	for _, row := range rows {
		sales += row.SalesAmount
		customers += row.Customers
	}
	if customers == 0 {
		return 0, false
	}
	return float64(sales) / float64(customers), true
}

func spendBreakdown(now, before []analytics.StoreSpend) PaperSection {
	section := PaperSection{Title: "店舗別の内訳（前年との差の大きい順に 5 つ）", Table: PaperTable{Columns: []PaperColumn{
		{Label: "店舗"}, {Label: "今月（円）", Numeric: true}, {Label: "前年（円）", Numeric: true}, {Label: "差（円）", Numeric: true}}}}
	type item struct {
		name        string
		now, before float64
	}
	var items []item
	for _, row := range now {
		if row.AvgSpend == nil {
			continue
		}
		for _, old := range before {
			if old.StoreID == row.StoreID && old.AvgSpend != nil {
				items = append(items, item{row.StoreName, *row.AvgSpend, *old.AvgSpend})
			}
		}
	}
	slices.SortStableFunc(items, func(a, b item) int { return cmp.Compare(math.Abs(b.now-b.before), math.Abs(a.now-a.before)) })
	for _, it := range items[:min(len(items), PaperBreakdownRows)] {
		section.Table.Rows = append(section.Table.Rows, []string{it.name, rounded(it.now), rounded(it.before), signedRounded(it.now - it.before)})
	}
	if len(items) == 0 {
		section.Table = PaperTable{Note: "前年の同じ月と比べられる店舗が、ありません。"}
	}
	return section
}

func (s *Service) repeatPaper(ctx context.Context, paper *Paper, report analytics.RepeatReport, data DataPeriod) error {
	paper.Table = PaperTable{Columns: []PaperColumn{{Label: "地域"}, {Label: "来た会員", Numeric: true}, {Label: "2 回以上", Numeric: true},
		{Label: "リピート率", Numeric: true}}}
	chart := &PaperChart{Type: ChartBar, Title: "地域別のリピート率", Unit: "%"}
	series := PaperSeries{Name: "リピート率"}
	for _, row := range report.Rows[:min(len(report.Rows), PaperTableRows)] {
		paper.Table.Rows = append(paper.Table.Rows, []string{row.RegionName, amount(int64(row.VisitingMembers)), amount(int64(row.RepeatMembers)), optionalPercent(row.Rate)})
		chart.Labels = append(chart.Labels, row.RegionName)
		if row.Rate != nil {
			series.Values = append(series.Values, value(math.Round(*row.Rate*1000)/10))
		} else {
			series.Values = append(series.Values, nil)
		}
	}
	chart.Series = []PaperSeries{series}
	if len(report.Rows) > 0 {
		paper.Chart = chart
	}
	now, nowOK := overallRepeat(report.Rows)
	diff := PaperSection{Title: "前年の同じ月との差"}
	beforeMonth := report.Month.AddDate(-1, 0, 0)
	if beforeMonth.AddDate(0, 1, -1).Before(data.First) {
		diff.Note = fmt.Sprintf("前年の同じ月（%s）は、データがある期間の外です。", beforeMonth.Format(monthText))
		paper.Analysis = []PaperSection{diff}
	} else {
		before, err := s.sales.Repeat(ctx, &beforeMonth)
		if err != nil {
			return err
		}
		then, thenOK := overallRepeat(before.Rows)
		if nowOK && thenOK {
			diff.Facts = []PaperFact{{Term: "今月", Text: percent(now, 1)}, {Term: "前年の同じ月", Text: percent(then, 1)},
				{Term: "差", Text: signedPoints(now - then)}}
		} else {
			diff.Note = "会員の来店のデータがない月があり、比べられません。"
		}
		paper.Analysis = []PaperSection{diff, repeatBreakdown(report.Rows, before.Rows)}
	}
	if nowOK {
		paper.Summary = "全体のリピート率は " + percent(now, 1) + "。"
	}
	return nil
}

func overallRepeat(rows []analytics.RegionRepeat) (float64, bool) {
	var visiting, repeat int
	for _, row := range rows {
		visiting += row.VisitingMembers
		repeat += row.RepeatMembers
	}
	if visiting == 0 {
		return 0, false
	}
	return float64(repeat) / float64(visiting), true
}

func repeatBreakdown(now, before []analytics.RegionRepeat) PaperSection {
	section := PaperSection{Title: "地域別の内訳（前年との差の大きい順に 5 つ）", Table: PaperTable{Columns: []PaperColumn{
		{Label: "地域"}, {Label: "今月", Numeric: true}, {Label: "前年", Numeric: true}, {Label: "差", Numeric: true}}}}
	type item struct {
		name        string
		now, before float64
	}
	var items []item
	for _, row := range now {
		for _, old := range before {
			if old.RegionID == row.RegionID && row.Rate != nil && old.Rate != nil {
				items = append(items, item{row.RegionName, *row.Rate, *old.Rate})
			}
		}
	}
	slices.SortStableFunc(items, func(a, b item) int { return cmp.Compare(math.Abs(b.now-b.before), math.Abs(a.now-a.before)) })
	for _, it := range items[:min(len(items), PaperBreakdownRows)] {
		section.Table.Rows = append(section.Table.Rows, []string{it.name, percent(it.now, 1), percent(it.before, 1), signedPoints(it.now - it.before)})
	}
	if len(items) == 0 {
		section.Table = PaperTable{Note: "前年の同じ月と比べられる地域が、ありません。"}
	}
	return section
}
