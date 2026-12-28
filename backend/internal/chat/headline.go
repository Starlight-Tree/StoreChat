package chat

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

// 売上と売れ筋の、答えの文（docs/adr/0084-verified-questions.md）。only は、質問で言われて絞った店舗（なければ nil）。

// salesMessage は、売上の答えの文。切り口が 1 つで、比べた売上なら、結論を先に言う。
func salesMessage(result analytics.Result, only *access.Store) string {
	if result.Compare != "" && len(result.GroupBy) == 1 {
		if len(result.Rows) == 1 {
			if text := oneRowHeadline(result, only); text != "" {
				return text
			}
		} else if lead := comparedHeadline(result, only); lead != "" {
			return lead + salesTitle(result, nil)
		}
	}
	return salesTitle(result, only)
}

// salesTitle は、何の売上かの文（「渋谷店の、カテゴリ別の売上と、前年同月比です。」）。
func salesTitle(result analytics.Result, only *access.Store) string {
	groupBy, subject := result.GroupBy, ""
	if only != nil { // 1 店舗だけなので、「店舗別」とは言わない
		subject = only.Name
		groupBy = slices.DeleteFunc(slices.Clone(groupBy), func(d analytics.Dimension) bool { return d == analytics.Store })
	}
	if filter := result.Filter; filter != nil {
		if subject != "" {
			subject += "の"
		}
		subject += filter.Label()
		if len(filter.Products) > 1 && !slices.Contains(result.GroupBy, analytics.Product) {
			subject += "の合計"
		}
	}
	message := "売上"
	if len(groupBy) > 0 {
		message = analytics.DimensionText(groupBy) + "の売上"
	}
	if subject != "" {
		join := "の、"
		if len(groupBy) == 0 {
			join = "の"
		}
		message = spaced(subject) + join + message
	}
	if result.Compare != "" {
		message += "と、" + comparisonLabels[result.Compare]
	}
	return message + "です。"
}

// comparedHeadline は、全体が減っていれば、いちばん減った行、増えていれば、いちばん増えた行を言う文。
// 比べる相手のデータがない行は、数えない。全体が変わらないか、比べられる行がなければ、空。
func comparedHeadline(result analytics.Result, only *access.Store) string {
	var total int64
	var most, least *analytics.Row
	diff := func(row *analytics.Row) int64 { return row.SalesAmount - *row.CompareAmount }
	for i := range result.Rows {
		row := &result.Rows[i]
		if row.CompareAmount == nil {
			continue
		}
		total += diff(row)
		if most == nil || diff(row) > diff(most) {
			most = row
		}
		if least == nil || diff(row) < diff(least) {
			least = row
		}
	}
	picked, verb, sign := most, "増えた", "+"
	switch {
	case total == 0:
		return ""
	case total < 0:
		picked, verb, sign = least, "減った", "-"
	}
	moved := sign + roundYen(absolute(diff(picked)))
	if picked.Ratio != nil {
		moved += "、" + growth(*picked.Ratio)
	}
	place := ""
	if only != nil {
		place = only.Name + "で、"
	}
	return fmt.Sprintf("%sいちばん%sのは、%s（%s）です。", place, verb, cellOf(*picked, result.GroupBy[0]), moved)
}

// oneRowHeadline は、行が 1 つだけの、比べた売上の文。比べる相手のデータがなければ、空。
func oneRowHeadline(result analytics.Result, only *access.Store) string {
	row := result.Rows[0]
	if row.CompareAmount == nil {
		return ""
	}
	var names []string
	add := func(name string) {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	if only != nil {
		add(only.Name)
	}
	if result.Filter != nil {
		add(result.Filter.Label())
	}
	add(cellOf(row, result.GroupBy[0]))
	var subject strings.Builder
	for _, name := range names {
		subject.WriteString(spaced(name) + "の")
	}
	wholeMonth := isMonth(result.From, result.To)
	switch {
	case wholeMonth:
		subject.WriteString(result.From.Format(monthText) + "の売上")
	case result.From.Day() == 1: // データが月の途中まで
		subject.WriteString(fmt.Sprintf("%sの売上（%d 日まで）", result.From.Format(monthText), result.To.Day()))
	default:
		subject.WriteString(" " + span(result.From, result.To) + " の売上")
	}
	before := comparedTo(result.Compare, wholeMonth)

	diff := row.SalesAmount - *row.CompareAmount
	text := fmt.Sprintf("%sは %sで、%s", subject.String(), roundYen(row.SalesAmount), before)
	moved := roundYen(absolute(diff))
	if *row.CompareAmount != 0 {
		ratio := float64(diff) / float64(*row.CompareAmount)
		if math.Abs(ratio) < flatChange {
			return fmt.Sprintf("%sとほぼ同じです（%+.1f%%）。", text, ratio*100)
		}
		moved += fmt.Sprintf("（%.1f%%）", math.Abs(ratio)*100)
	}
	ended := "増えました"
	if diff < 0 {
		ended = "減りました"
	}
	return text + "より " + moved + ended + "。"
}

// rankingMessage は、売れ筋の答えの文。期間がちょうど 1 か月なら、月で書く。
func rankingMessage(ranking analytics.Ranking, only *access.Store) string {
	place := ""
	if only != nil {
		place = only.Name + "の"
	}
	if isMonth(ranking.From, ranking.To) {
		return place + ranking.From.Format(monthText) + "の、売れ筋と死に筋の商品です。"
	}
	if place != "" {
		place += " "
	}
	return place + span(ranking.From, ranking.To) + " の売れ筋と死に筋の商品です。"
}

// isMonth は、期間が、1 日から月末までの、ちょうど 1 か月か。
func isMonth(from, to time.Time) bool {
	return from.Equal(analytics.FirstOfMonth(from)) && to.Equal(from.AddDate(0, 1, -1))
}
