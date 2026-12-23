package chat

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/forecast"
	"storechat/internal/usage"
)

// A3 のレポート（docs/adr/0059-a3-report.md）を組む。会話に残った答えの条件で、チャットと同じ集計を呼び直す。
// 残った結果の値は使わない（紙の数字が、集計と一致する。N-01）。AI は呼ばない。

var (
	// ErrNoAnswer は、会話に求めた答えがないことを表す（ほかの人の会話も同じ）。
	ErrNoAnswer = errors.New("その答えがありません")
	// ErrInvalidPaper は、レポートにできない求めを表す。
	ErrInvalidPaper = errors.New("レポートにできない求めです")
)

func invalidPaper(reason string) error { return fmt.Errorf("%w: %s", ErrInvalidPaper, reason) }

// PaperPrinter は、紙を PDF にする（chat/pdf が実装する）。
type PaperPrinter interface {
	Print(paper Paper) ([]byte, error)
}

// PaperRequest は、紙の求め。Answer は、結果のある答えを、会話の古い順に数えた番号（1 から）。
type PaperRequest struct {
	Conversation string
	Answer       int
	Measures     Measures
}

const paperNote = "データはすべて架空のサンプルです。"

var japan = time.FixedZone("JST", 9*60*60)

// storedResult は、会話に残った答え（API の返事の JSON。chat/http が残す）の結果のうち、集計し直すのに要る項目。
type storedResult struct {
	Kind    string                `json:"kind"`
	GroupBy []analytics.Dimension `json:"group_by"`
	Period  *struct {
		From string `json:"from"`
		To   string `json:"to"`
	} `json:"period"`
	Compare analytics.Comparison `json:"compare"`
	Month   string               `json:"month"`
	Top     []json.RawMessage    `json:"top"`
	Product *struct {
		ID int `json:"product_id"`
	} `json:"product"`
	Store *struct {
		ID int `json:"store_id"`
	} `json:"store"`
	HorizonDays int `json:"horizon_days"`
}

// Paper は、userID の会話の答えから、A3 のレポートの紙を作る。紙を作るたびに、ガイドの回数に 1 回と数える。
// ないか、ほかの人の答えは ErrNoAnswer、作れない求めは ErrInvalidPaper、ガイドの上限なら usage.ErrLimitReached。
func (s *Service) Paper(ctx context.Context, userID int, request PaperRequest) (Paper, error) {
	if request.Answer < 1 {
		return Paper{}, invalidPaper("答えの番号は 1 からです")
	}
	m := request.Measures
	for _, text := range []string{m.Action, m.Owner, m.Due, m.Check} {
		if utf8.RuneCountInString(text) > MeasureMaxRunes {
			return Paper{}, invalidPaper(fmt.Sprintf("対策の欄は、%d 字までです", MeasureMaxRunes))
		}
	}
	if s.usage == nil {
		return Paper{}, errors.New("レポートを作るには、質問の記録が要ります")
	}
	if err := s.usage.CheckGuide(ctx, userID); err != nil {
		return Paper{}, err
	}
	answer, err := s.usage.Answer(ctx, userID, request.Conversation, request.Answer)
	if errors.Is(err, usage.ErrNoAnswer) {
		return Paper{}, ErrNoAnswer
	}
	if err != nil {
		return Paper{}, err
	}
	var stored struct {
		Result storedResult `json:"result"`
	}
	if err := json.Unmarshal(answer.Reply, &stored); err != nil {
		return Paper{}, fmt.Errorf("会話の答えを読めません: %w", err)
	}
	if stored.Result.Kind == "calculation" {
		return Paper{}, invalidPaper("計算方法の答えは、レポートにできません")
	}
	first, last, err := s.sales.DataPeriod(ctx)
	if err != nil {
		return Paper{}, err
	}
	data := DataPeriod{First: first, Last: last}
	reply, err := s.rerun(ctx, stored.Result, data)
	if err != nil {
		return Paper{}, err
	}
	if reply.Outcome != Answered {
		return Paper{}, invalidPaper("その答えの条件では、いまは集計できません")
	}
	paper, err := s.compose(ctx, answer, reply, data)
	if err != nil {
		return Paper{}, err
	}
	paper.Measures = request.Measures
	// 利用者が待つのをやめても、残す
	if _, err := s.usage.RecordReport(context.WithoutCancel(ctx), userID, answer.Question); errors.Is(err, usage.ErrLimitReached) {
		return Paper{}, err // 確かめたあとに、同時に届いた答えで上限に達した
	} else if err != nil {
		slog.ErrorContext(ctx, "レポートを記録できません", "error", err)
	}
	return paper, nil
}

// PrintPaper は、紙を A3 横 1 枚の PDF にする。
func (s *Service) PrintPaper(paper Paper) ([]byte, error) {
	if s.printer == nil {
		return nil, errors.New("PDF を作る部品がありません")
	}
	return s.printer.Print(paper)
}

// rerun は、残った答えの条件で、チャットとガイドと同じ集計を呼び直す。
func (s *Service) rerun(ctx context.Context, r storedResult, data DataPeriod) (Reply, error) {
	input := func(fields map[string]any) json.RawMessage {
		raw, _ := json.Marshal(fields)
		return raw
	}
	period := func(fields map[string]any) map[string]any {
		if r.Period != nil {
			fields["from"], fields["to"] = r.Period.From, r.Period.To
		}
		return fields
	}
	switch r.Kind {
	case "sales":
		fields := period(map[string]any{"group_by": r.GroupBy})
		if r.Compare != "" {
			fields["compare"] = r.Compare
		}
		return s.answerSales(ctx, input(fields), data)
	case "ranking":
		n := len(r.Top)
		if n == 0 {
			n = defaultRankingSize
		}
		return s.answerRanking(ctx, input(period(map[string]any{"n": n})), data)
	case "inventory":
		return s.answerInventory(ctx, input(map[string]any{"report": ReportTurnover, "month": r.Month}), data)
	case "stockouts":
		return s.answerInventory(ctx, input(map[string]any{"report": ReportStockouts, "month": r.Month}), data)
	case "spend":
		return s.answerCustomers(ctx, input(map[string]any{"report": ReportSpend, "month": r.Month}), data)
	case "repeat":
		if _, limited := access.Limited(ctx); limited {
			return Reply{}, access.ErrForbidden
		}
		return s.answerCustomers(ctx, input(map[string]any{"report": ReportRepeat, "month": r.Month}), data)
	case "forecast":
		if s.forecasts == nil || r.Product == nil {
			return unsupported(), nil
		}
		query := forecast.Query{ProductID: r.Product.ID, HorizonDays: r.HorizonDays}
		if r.Store != nil {
			query.StoreID = &r.Store.ID
		}
		result, err := s.forecasts.Get(ctx, query)
		if errors.Is(err, forecast.ErrNotFound) || errors.Is(err, forecast.ErrInvalidQuery) {
			return unsupported(), nil
		}
		if err != nil {
			return Reply{}, err
		}
		return forecastReply(result, r.HorizonDays), nil
	case "forecast_accuracy":
		return s.answerAccuracy(ctx, input(map[string]any{}))
	}
	return Reply{}, invalidPaper("レポートにできない種類の答えです")
}

// compose は、集計し直した答えから、紙の部品を組む。
func (s *Service) compose(ctx context.Context, answer usage.Answer, reply Reply, data DataPeriod) (Paper, error) {
	store := "全店舗"
	if limited, ok := access.Limited(ctx); ok {
		store = limited.Name + "だけ"
	}
	paper := Paper{Title: answer.Question, Created: s.now(), Note: paperNote}
	period, target := "", PaperFact{Term: "カテゴリ", Text: "すべて"}
	var err error
	switch report := reply.Report.(type) {
	case nil:
		if reply.Result == nil {
			return Paper{}, invalidPaper("結果のない答えです")
		}
		period = span(reply.Result.From, reply.Result.To)
		err = s.salesPaper(ctx, &paper, *reply.Result, data)
	case analytics.Ranking:
		period = span(report.From, report.To)
		err = s.rankingPaper(ctx, &paper, report, data)
	case analytics.InventoryReport:
		period = report.Month.Format(monthText)
		inventoryPaper(&paper, report)
		paper.Analysis, err = s.stockSections(ctx, nil)
	case analytics.StockoutReport:
		period = report.Month.Format(monthText)
		stockoutPaper(&paper, report)
		paper.Analysis, err = s.stockSections(ctx, nil)
	case analytics.SpendReport:
		period = report.Month.Format(monthText)
		err = s.spendPaper(ctx, &paper, report, data)
	case analytics.RepeatReport:
		period = report.Month.Format(monthText)
		err = s.repeatPaper(ctx, &paper, report, data)
	case forecast.Forecast:
		if n := len(report.Predictions); n > 0 {
			period = span(report.Predictions[0].Date, report.Predictions[n-1].Date)
		}
		target = PaperFact{Term: "商品", Text: report.Product.Name}
		if report.Store != nil && store == "全店舗" {
			store = report.Store.Name
		}
		forecastPaper(&paper, report)
		var only *int
		if report.Store != nil {
			only = &report.Store.ID
		}
		paper.Analysis, err = s.stockSections(ctx, only)
	case forecast.Summary:
		period = span(report.Accuracy.From, report.Accuracy.To)
		target = PaperFact{Term: "商品", Text: fmt.Sprintf("%d 商品", report.Products)}
		accuracyPaper(&paper, report)
		paper.Analysis, err = s.stockSections(ctx, nil)
	default:
		return Paper{}, invalidPaper("レポートにできない種類の答えです")
	}
	if err != nil {
		return Paper{}, err
	}
	paper.Facts = []PaperFact{
		{Term: "期間", Text: period}, {Term: "店舗", Text: store}, target,
		{Term: "データの最終日", Text: data.Last.Format(time.DateOnly)},
		{Term: "作成日", Text: paper.Created.In(japan).Format(time.DateOnly)},
		{Term: "作った人", Text: answer.Author},
	}
	if paper.Basis, err = s.basisText(ctx, reply, data); err != nil {
		return Paper{}, err
	}
	return paper, nil
}

// basisText は、下の帯の根拠。「どう計算した？」と同じ条件を 1 行にする。
func (s *Service) basisText(ctx context.Context, reply Reply, data DataPeriod) (string, error) {
	conditions := conditionsOf(reply)
	if store, limited := access.Limited(ctx); limited {
		if _, summary := reply.Report.(forecast.Summary); !summary {
			conditions = append(conditions, Condition{"店舗", store.Name + "だけ"})
		}
	}
	parts := make([]string, len(conditions))
	for i, c := range conditions {
		parts[i] = c.Label + "：" + c.Value
	}
	text := strings.Join(parts, "／") + "。データがある期間：" + span(data.First, data.Last)
	updated, err := s.sales.UpdatedOn(ctx)
	if err != nil {
		return "", err
	}
	if !updated.IsZero() {
		text += "（データを作った日 " + updated.Format(time.DateOnly) + "）"
	}
	return text + "。", nil
}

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

func rowLabel(row analytics.Row, groupBy []analytics.Dimension) string {
	cells := make([]string, len(groupBy))
	for i, dimension := range groupBy {
		cells[i] = cellOf(row, dimension)
	}
	return strings.Join(cells, "・")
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

	sections, change, err := s.salesSections(ctx, result.From, result.To, data)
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
	title := dimensionLabels[dimension] + "の売上"
	if dimension == analytics.Month || dimension == analytics.Hour {
		chart := &PaperChart{Type: ChartLine, Title: title, Unit: "円"}
		now := PaperSeries{Name: "売上"}
		before := PaperSeries{Name: "比べる期間", Dashed: true}
		for _, row := range result.Rows {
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
	rows := slices.Clone(result.Rows)
	slices.SortStableFunc(rows, func(a, b analytics.Row) int { return cmp.Compare(b.SalesAmount, a.SalesAmount) })
	rows = rows[:min(len(rows), PaperTableRows)]
	chart := &PaperChart{Type: ChartBar, Title: title, Unit: "円"}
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
		chart := &PaperChart{Type: ChartBar, Title: "売れ筋（売上の多い順）", Unit: "円"}
		series := PaperSeries{Name: "売上"}
		for _, product := range ranking.Top[:min(len(ranking.Top), PaperTableRows)] {
			chart.Labels = append(chart.Labels, product.ProductName)
			series.Values = append(series.Values, value(float64(product.SalesAmount)))
		}
		chart.Series = []PaperSeries{series}
		paper.Chart = chart
		best := ranking.Top[0]
		paper.Summary = fmt.Sprintf("いちばん売れたのは%s（%s）", best.ProductName, yen(best.SalesAmount))
		if len(ranking.Bottom) > 0 {
			worst := ranking.Bottom[0]
			paper.Summary += fmt.Sprintf("、いちばん売れなかったのは%s（%s）", worst.ProductName, yen(worst.SalesAmount))
		}
		paper.Summary += "。"
	}
	sections, _, err := s.salesSections(ctx, ranking.From, ranking.To, data)
	paper.Analysis = sections
	return err
}

// salesSections は、売上の中の欄: 前年の同じ期間との差と、店舗別（店長には出さない）・カテゴリ別の内訳。
// change は、今期 ÷ 前年。比べられなければ nil。
func (s *Service) salesSections(ctx context.Context, from, to time.Time, data DataPeriod) ([]PaperSection, *float64, error) {
	beforeFrom, beforeTo := analytics.PeriodMonthsAgo(from, to, 12)
	diff := PaperSection{Title: "前年の同じ期間との差"}
	if beforeFrom.Before(data.First) {
		diff.Note = fmt.Sprintf("前年の同じ期間（%s）は、データがある期間の外です（データは %s から）。",
			span(beforeFrom, beforeTo), data.First.Format(time.DateOnly))
		return []PaperSection{diff}, nil, nil
	}
	total := func(dimension analytics.Dimension, from, to time.Time) ([]analytics.Row, error) {
		result, err := s.sales.Total(ctx, analytics.Query{GroupBy: []analytics.Dimension{dimension}, From: &from, To: &to})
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
	nowCategories, err := total(analytics.Category, from, to)
	if err != nil {
		return nil, nil, err
	}
	beforeCategories, err := total(analytics.Category, beforeFrom, beforeTo)
	if err != nil {
		return nil, nil, err
	}
	sections = append(sections, breakdown("カテゴリ別の内訳（前年との差の大きい順に 5 つ）", "カテゴリ",
		nowCategories, beforeCategories, func(row analytics.Row) string { return row.CategoryName }))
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
	reorder.Note = "発注点は、次の入庫の前の日までの予測需要に、安全在庫を足した数。発注の数は決めない。"
	return []PaperSection{outlook, reorder}, nil
}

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

/* ---------- 予測 ---------- */

func forecastPaper(paper *Paper, report forecast.Forecast) {
	chart := &PaperChart{Type: ChartLine, Title: "販売数の実績と予測", Unit: "個"}
	actual := PaperSeries{Name: "実績"}
	predicted := PaperSeries{Name: "予測", Dashed: true}
	for _, day := range report.Actuals {
		chart.Labels = append(chart.Labels, day.Date.Format("01-02"))
		actual.Values = append(actual.Values, value(float64(day.Units)))
		predicted.Values = append(predicted.Values, nil)
	}
	var total float64
	for i, day := range report.Predictions {
		chart.Labels = append(chart.Labels, day.Date.Format("01-02"))
		actual.Values = append(actual.Values, nil)
		predicted.Values = append(predicted.Values, value(day.Units))
		// 実績の最後の日から、予測の線をつなぐ
		if i == 0 && len(report.Actuals) > 0 {
			last := float64(report.Actuals[len(report.Actuals)-1].Units)
			predicted.Values[len(report.Actuals)-1] = &last
		}
		total += day.Units
	}
	chart.Series = []PaperSeries{actual, predicted}
	paper.Chart = chart
	paper.Table = PaperTable{Columns: []PaperColumn{{Label: "日付"}, {Label: "予測（個）", Numeric: true}}}
	shown := report.Predictions[:min(len(report.Predictions), PaperTableRows)]
	for _, day := range shown {
		paper.Table.Rows = append(paper.Table.Rows, []string{day.Date.Format(time.DateOnly), decimal(day.Units, 1)})
	}
	if len(report.Predictions) > len(shown) {
		paper.Table.Note = fmt.Sprintf("全 %d 日のうち、最初の %d 日。全部は、答えの表から CSV で保存できます。", len(report.Predictions), len(shown))
	}
	if n := len(report.Predictions); n > 0 {
		paper.Summary = fmt.Sprintf("%sの先 %d 日の販売数の予測は、合計 %s 個（1 日あたり %s 個）。",
			spaced(forecastSubject(report)), n, decimal(total, 1), decimal(total/float64(n), 1))
	}
}

func accuracyPaper(paper *Paper, summary forecast.Summary) {
	paper.Table = PaperTable{Columns: []PaperColumn{{Label: "方法"}, {Label: "RMSSE（小さいほど当たる）", Numeric: true}}, Rows: [][]string{
		{"予測（" + summary.Method + "）", decimal(summary.Accuracy.Score, 3)},
		{"7 日前の値（基準）", decimal(summary.Accuracy.BaselineScore, 3)},
	}, Note: fmt.Sprintf("%d 商品のうち %d 商品で、7 日前の値より当たった。", summary.Products, summary.Better)}
	paper.Chart = &PaperChart{Type: ChartBar, Title: "予測の誤差（RMSSE）", Labels: []string{"予測", "7 日前の値"},
		Series: []PaperSeries{{Name: "RMSSE", Values: []*float64{value(summary.Accuracy.Score), value(summary.Accuracy.BaselineScore)}}}}
	if summary.Accuracy.BaselineScore > 0 {
		better := (1 - summary.Accuracy.Score/summary.Accuracy.BaselineScore) * 100
		paper.Summary = fmt.Sprintf("予測の誤差は、7 日前の値より %s%% 小さい（%d 商品のうち %d 商品で当たった）。",
			strconv.FormatFloat(better, 'f', 1, 64), summary.Products, summary.Better)
	}
}

/* ---------- 数の書き方（画面の frontend/lib/format.ts と同じ） ---------- */

func value(v float64) *float64 { return &v }

func optional(v *int64) *float64 {
	if v == nil {
		return nil
	}
	return value(float64(*v))
}

func absolute(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// amount は、桁を区切った整数（8900 → "8,900"）。
func amount(v int64) string {
	digits := strconv.FormatInt(absolute(v), 10)
	var b strings.Builder
	if v < 0 {
		b.WriteByte('-')
	}
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func yen(v int64) string { return amount(v) + " 円" }

// signed は、増減の整数（"+3,900"・"-1,200"・"±0"）。
func signed(v int64) string {
	switch {
	case v > 0:
		return "+" + amount(v)
	case v < 0:
		return amount(v)
	}
	return "±0"
}

func signedYen(v int64) string { return signed(v) + " 円" }

func rounded(v float64) string { return amount(int64(math.Round(v))) }

func signedRounded(v float64) string { return signed(int64(math.Round(v))) }

func optionalRounded(v *float64) string {
	if v == nil {
		return "—"
	}
	return rounded(*v)
}

func decimal(v float64, digits int) string { return strconv.FormatFloat(v, 'f', digits, 64) }

func optionalDecimal(v *float64, digits int) string {
	if v == nil {
		return "—"
	}
	return decimal(*v, digits)
}

// percent は、比（1.05 → "105.0%"）。
func percent(v float64, digits int) string { return decimal(v*100, digits) + "%" }

func optionalPercent(v *float64) string {
	if v == nil {
		return "—"
	}
	return percent(*v, 1)
}

// signedPoints は、割合の差（0.012 → "+1.2 ポイント"）。
func signedPoints(v float64) string {
	text := decimal(math.Abs(v)*100, 1)
	switch {
	case text == "0.0":
		return "±0.0 ポイント"
	case v > 0:
		return "+" + text + " ポイント"
	}
	return "-" + text + " ポイント"
}

// growth は、増減の比（1.026 → "+2.6%"、0.98 → "-2.0%"、丸めて 0 なら "±0.0%"）。
func growth(ratio float64) string {
	change := (ratio - 1) * 100
	digits := decimal(math.Abs(change), 1)
	switch {
	case digits == "0.0":
		return "±0.0%"
	case change > 0:
		return "+" + digits + "%"
	}
	return "-" + digits + "%"
}

// againstLastYear は、「前年より 3.9% 増」の形（ADR-0044 の要点と同じ）。
func againstLastYear(ratio float64) string {
	text := growth(ratio)
	if strings.HasPrefix(text, "±") {
		return "前年と同じ（" + text + "）"
	}
	direction := "増"
	if strings.HasPrefix(text, "-") {
		direction = "減"
	}
	return "前年より " + text[1:] + " " + direction
}
