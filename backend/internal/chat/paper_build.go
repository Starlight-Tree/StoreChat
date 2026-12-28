package chat

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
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
	Answer       int   // 結果のある答えを、会話の古い順に数えた番号（1 から）
	AnswerID     int64 // 答えの番号（Reply.LogID）。0 でなければ、Answer より先に使う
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
	Compare       analytics.Comparison `json:"compare"`
	ProductFilter *struct {
		Word     string `json:"word"`
		Products []struct {
			ID int `json:"product_id"`
		} `json:"products"`
	} `json:"product_filter"`
	Month   string            `json:"month"`
	Top     []json.RawMessage `json:"top"`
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
	if request.AnswerID < 0 || request.AnswerID == 0 && request.Answer < 1 {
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
	var answer usage.Answer
	var err error
	if request.AnswerID != 0 {
		answer, err = s.usage.AnswerByID(ctx, userID, request.Conversation, request.AnswerID)
	} else {
		answer, err = s.usage.Answer(ctx, userID, request.Conversation, request.Answer)
	}
	if errors.Is(err, usage.ErrNoAnswer) {
		return Paper{}, ErrNoAnswer
	}
	if err != nil {
		return Paper{}, err
	}
	var stored struct {
		Result     storedResult `json:"result"`
		StoreScope *struct {
			ID   int    `json:"store_id"`
			Name string `json:"store_name"`
		} `json:"store_scope"`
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
	// 1 店舗に絞った答えは、同じ店舗だけで集計し直す（docs/adr/0084-verified-questions.md）
	scoped := ctx
	if scope := stored.StoreScope; scope != nil {
		if own, limited := access.Limited(ctx); limited && own.ID != scope.ID {
			return Paper{}, invalidPaper("担当の店舗の答えではありません")
		}
		scoped = access.Limit(ctx, access.Store{ID: scope.ID, Name: scope.Name})
	}
	reply, err := s.rerun(scoped, stored.Result, data)
	if err != nil {
		return Paper{}, err
	}
	if reply.Outcome != Answered {
		return Paper{}, invalidPaper("その答えの条件では、いまは集計できません")
	}
	paper, err := s.compose(scoped, answer, reply, data)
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
	period := func(fields map[string]any) map[string]any {
		if r.Period != nil {
			fields["from"], fields["to"] = r.Period.From, r.Period.To
		}
		return fields
	}
	switch topic := GuideTopic(r.Kind); topic { // 種類の名前は、ガイドと同じ
	case GuideSales:
		if r.ProductFilter != nil {
			return s.rerunProductSales(ctx, r, data)
		}
		fields := period(map[string]any{"group_by": r.GroupBy})
		if r.Compare != "" {
			fields["compare"] = r.Compare
		}
		return s.answerSales(ctx, asker{}, rawInput(fields), data)
	case GuideRanking:
		n := len(r.Top)
		if n == 0 {
			n = defaultRankingSize
		}
		return s.answerRanking(ctx, rawInput(period(map[string]any{"n": n})), data)
	case GuideInventory, GuideStockouts, GuideSpend, GuideRepeat:
		return s.monthlyReply(ctx, topic, r.Month, data)
	case GuideForecast:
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
	case GuideForecastAccuracy:
		return s.answerAccuracy(ctx, rawInput(map[string]any{}))
	}
	return Reply{}, invalidPaper("レポートにできない種類の答えです")
}

// rerunProductSales は、商品で絞った売上の答えを、同じ商品で集計し直す。
func (s *Service) rerunProductSales(ctx context.Context, r storedResult, data DataPeriod) (Reply, error) {
	if r.Period == nil {
		return unsupported(), nil
	}
	from, to, ok := periodInput{From: r.Period.From, To: r.Period.To}.resolve(data)
	if !ok {
		return unsupported(), nil
	}
	query := analytics.Query{GroupBy: r.GroupBy, Compare: r.Compare, From: from, To: to}
	for _, product := range r.ProductFilter.Products {
		query.ProductIDs = append(query.ProductIDs, product.ID)
	}
	if len(query.ProductIDs) == 0 {
		return unsupported(), nil // 絞らない売上を、絞った紙として出さない
	}
	reply, err := s.totalSales(ctx, query, r.ProductFilter.Word, nil, data)
	if errors.Is(err, analytics.ErrInvalidQuery) {
		return unsupported(), nil // もうない商品
	}
	return reply, err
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
		if filter := reply.Result.Filter; filter != nil {
			target = PaperFact{Term: "商品", Text: filter.Label()}
		}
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
	conditions := scopedConditions(ctx, reply)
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
