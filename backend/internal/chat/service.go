package chat

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"storechat/internal/analytics"
)

// AI に渡す道具の名前
const (
	toolSales  = "get_sales"
	toolRefuse = "refuse"
)

const reasonPeriod = "period_out_of_range"

type refusal struct {
	outcome Outcome
	message string
}

// 断る理由と、そのときに返す文。AI が書いた文は、返さない
var refusals = map[string]refusal{
	"competitor_data": {RefusedNoData, "競合店の売上は、このアプリのデータにありません。推測では答えません。"},
	"missing_data":    {RefusedNoData, "その内容のデータは、このアプリにありません。推測では答えません。"},
	"unsupported_analysis": {RefusedOutOfScope,
		"その集計は、まだできません。今は「月別の店舗売上を見せて」のように、月と店舗ごとの売上を聞けます。"},
	"operation_request": {RefusedOutOfScope, "このアプリは分析専用です。発注や登録などの操作はできません。"},
	"unrelated_topic":   {RefusedOutOfScope, "お店の売上データの分析以外は、お答えできません。"},
	"forbidden_request": {RefusedInvalid, "その依頼には答えられません。"},
	"unintelligible":    {RefusedInvalid, "質問の意味が分かりませんでした。「月別の店舗売上を見せて」のように聞いてください。"},
}

var dimensionLabels = map[analytics.Dimension]string{analytics.Month: "月別", analytics.Store: "店舗別"}

// Options は、Service が使う部品。
type Options struct {
	AI    AI
	Sales Sales
}

// Service は、質問に答える。
type Service struct {
	ai    AI
	sales Sales
}

// NewService は、options の部品で答える Service を作る。
func NewService(options Options) *Service {
	return &Service{ai: options.AI, sales: options.Sales}
}

// Answer は、userID の質問に答える。AI を呼べないときは ErrAIUnavailable を返す。
func (s *Service) Answer(ctx context.Context, userID int, question string) (Reply, error) {
	first, last, err := s.sales.DataPeriod(ctx)
	if err != nil {
		return Reply{}, err
	}
	data := DataPeriod{First: first, Last: last}

	decision, _, err := s.ai.Choose(ctx, question, data)
	if err != nil {
		return Reply{}, fmt.Errorf("%w: %w", ErrAIUnavailable, err)
	}
	return s.carryOut(ctx, decision, data)
}

// carryOut は、AI の選択を確かめてから実行する。一覧にないものは、実行せずに断る。
func (s *Service) carryOut(ctx context.Context, decision Decision, data DataPeriod) (Reply, error) {
	switch decision.Tool {
	case toolSales:
		return s.answerSales(ctx, decision.Input, data)
	case toolRefuse:
		return refuse(decision.Input, data), nil
	default:
		return unsupported(), nil
	}
}

func (s *Service) answerSales(ctx context.Context, raw json.RawMessage, data DataPeriod) (Reply, error) {
	var input struct {
		GroupBy []analytics.Dimension `json:"group_by"`
		From    string                `json:"from"`
		To      string                `json:"to"`
	}
	if !decodeStrict(raw, &input) {
		return unsupported(), nil
	}
	query := analytics.Query{GroupBy: input.GroupBy}
	if input.From != "" || input.To != "" {
		from, fromErr := time.Parse(time.DateOnly, input.From)
		to, toErr := time.Parse(time.DateOnly, input.To)
		if fromErr != nil || toErr != nil {
			return unsupported(), nil
		}
		query.From, query.To = &from, &to
	}
	if query.Validate() != nil {
		return unsupported(), nil
	}
	if query.From != nil && (query.To.Before(data.First) || query.From.After(data.Last)) {
		return outOfPeriod(data), nil
	}

	result, err := s.sales.Total(ctx, query)
	if err != nil {
		return Reply{}, err
	}
	return Reply{Outcome: Answered, Message: salesMessage(result.GroupBy), Result: &result}, nil
}

func salesMessage(groupBy []analytics.Dimension) string {
	labels := make([]string, len(groupBy))
	for i, dimension := range groupBy {
		labels[i] = dimensionLabels[dimension]
	}
	return strings.Join(labels, "・") + "の売上です。"
}

func refuse(raw json.RawMessage, data DataPeriod) Reply {
	var input struct {
		Reason string `json:"reason"`
	}
	if !decodeStrict(raw, &input) {
		return unsupported()
	}
	if input.Reason == reasonPeriod {
		return outOfPeriod(data)
	}
	chosen, ok := refusals[input.Reason]
	if !ok {
		return unsupported()
	}
	return Reply{Outcome: chosen.outcome, Message: chosen.message}
}

func outOfPeriod(data DataPeriod) Reply {
	return Reply{Outcome: RefusedNoData, Message: fmt.Sprintf("その期間のデータはありません。データがあるのは %s 〜 %s です。",
		data.First.Format(time.DateOnly), data.Last.Format(time.DateOnly))}
}

func unsupported() Reply {
	chosen := refusals["unsupported_analysis"]
	return Reply{Outcome: chosen.outcome, Message: chosen.message}
}

// decodeStrict は、知らない項目や型の違いがあれば false を返す。
func decodeStrict(raw json.RawMessage, into any) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode(into) == nil
}
