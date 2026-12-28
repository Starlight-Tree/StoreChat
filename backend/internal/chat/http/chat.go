// Package http は、質問・ガイド・会話の履歴・A3 のレポートの入口（POST /chat、POST /chat/explore、GET /explorations、POST /guide、GET /catalog、GET /conversations、POST /reports/a3）。
// docs/adr/0033-feature-entrances.md。
package http

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/chat"
	"storechat/internal/forecast"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
	"storechat/internal/usage"
)

// 入口が使う部品。使う側のここで、必要な操作だけを宣言する。

// Chat は、質問への答えと、ガイドの答え。
type Chat interface {
	AnswerIn(ctx context.Context, userID int, conversation, question string) (chat.Reply, error)
	Guide(ctx context.Context, userID int, conversation string, request chat.GuideRequest) (chat.Reply, error)
	// Explore は、用意した集計で答えられずに断った質問を調べる（docs/adr/0072-bigquery-fallback.md）
	Explore(ctx context.Context, userID int, conversation string, logID int64) (chat.Reply, error)
	// Paper と PrintPaper は、A3 のレポート（docs/adr/0059-a3-report.md）
	Paper(ctx context.Context, userID int, request chat.PaperRequest) (chat.Paper, error)
	PrintPaper(paper chat.Paper) ([]byte, error)
}

// History は、会話の履歴の読み出しと、画面の途中の状態の保存。
type History interface {
	Conversations(ctx context.Context, userID int) ([]usage.ConversationSummary, error)
	Conversation(ctx context.Context, userID int, conversation string) ([]usage.Exchange, error)
	DeleteConversation(ctx context.Context, userID int, conversation string) (bool, error)
	SaveSteps(ctx context.Context, id int64, steps []byte) error
	SaveReply(ctx context.Context, id int64, reply []byte) error
}

// Sales は、ガイドで選べるもの。
type Sales interface {
	Catalog(ctx context.Context) (analytics.Catalog, error)
}

// Reviews は、調べた質問の一覧と採用（docs/adr/0075-adopted-queries.md）。
type Reviews interface {
	Explorations(ctx context.Context) ([]usage.Exploration, error)
	Exploration(ctx context.Context, id int64) (usage.Exploration, error)
	Adopt(ctx context.Context, id int64, sql string, reviewer int) error
	Reject(ctx context.Context, id int64) error
	Reopen(ctx context.Context, id int64) error
}

// Handlers は、質問・ガイド・会話の履歴・調べた質問の採用の入口。
type Handlers struct {
	chat    Chat
	history History
	sales   Sales
	reviews Reviews
}

// New は、質問・ガイド・会話の履歴・調べた質問の採用の入口を作る。
func New(chat Chat, history History, sales Sales, reviews Reviews) *Handlers {
	return &Handlers{chat: chat, history: history, sales: sales, reviews: reviews}
}

const maxQuestionLength = 500 // openapi.yaml の ChatRequest

// PostChat は POST /chat。
func (h *Handlers) PostChat(ctx context.Context, request api.PostChatRequestObject) (api.PostChatResponseObject, error) {
	started := time.Now()
	ctx = httpkit.RequestContext(ctx)
	body := request.Body
	if body == nil || strings.TrimSpace(body.Question) == "" || utf8.RuneCountInString(body.Question) > maxQuestionLength {
		return api.PostChat400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	}

	// 会話の番号がなければ、新しい会話にする
	conversation := uuid.New()
	if body.ConversationId != nil {
		conversation = *body.ConversationId
	}
	reply, err := h.chat.AnswerIn(ctx, httpkit.UserID(ctx), conversation.String(), body.Question)
	if errors.Is(err, chat.ErrAIUnavailable) {
		slog.ErrorContext(ctx, "AI を呼べません", "error", err)
		return api.PostChat502JSONResponse{Code: api.ErrorCodeAiUnavailable, Message: "いまは答えられません。少し待って、もう一度送ってください。"}, nil
	}
	if err != nil {
		return nil, err
	}

	response, err := h.respond(ctx, conversation, reply, started)
	if err != nil {
		return nil, err
	}
	return api.PostChat200JSONResponse(response), nil
}

// respond は、答えを API の形にする。会話の履歴のために、返す答えを残す。チャットとガイドで同じ。
// started は、要求を受けた時刻。かかった時間を答えに付けて残すので、過去の会話でも同じ時間が出る。
func (h *Handlers) respond(ctx context.Context, conversation uuid.UUID, reply chat.Reply, started time.Time) (api.ChatResponse, error) {
	result, err := chatResult(reply)
	if err != nil {
		return api.ChatResponse{}, err
	}
	response := api.ChatResponse{
		ConversationId: conversation, Outcome: api.ChatOutcome(reply.Outcome), Message: reply.Message, Result: result,
	}
	if reply.Note != "" {
		response.Note = &reply.Note
	}
	response.Choices = productChoices(reply.Choices)
	response.Preferences = usedPreferences(reply.Preferences)
	if reply.CanExplore {
		response.CanExplore = &reply.CanExplore
	}
	// 結果を絞った 1 店舗。質問で言われた店舗か、店長の担当の店舗（docs/adr/0084-verified-questions.md）
	store, limited := access.Limited(ctx)
	if !limited && reply.Store != nil {
		store, limited = *reply.Store, true
	}
	if limited && hasStoreNumbers(reply) {
		response.StoreScope = &api.Store{StoreId: int32(store.ID), StoreName: store.Name}
	}
	elapsed := int32(time.Since(started).Milliseconds())
	response.ElapsedMs = &elapsed
	if reply.LogID != 0 {
		response.AnswerId = &reply.LogID
		h.keep(ctx, reply.LogID, response)
	}
	return response, nil
}

// usedPreferences は、この答えで覚えた設定と、使った設定を API の形にする（docs/adr/0077-remembered-answers.md）。なければ nil。
func usedPreferences(used []chat.UsedPreference) *[]api.AnswerPreference {
	if len(used) == 0 {
		return nil
	}
	response := make([]api.AnswerPreference, len(used))
	for i, one := range used {
		status := api.Used
		if one.Remembered {
			status = api.Remembered
		}
		response[i] = api.AnswerPreference{PreferenceId: one.Preference.ID, Kind: api.PreferenceKind(one.Preference.Kind), Status: status, Text: one.Preference.Text()}
	}
	return &response
}

// hasStoreNumbers は、答えに店舗の数字があるか。予測の当たり具合と、計算方法の説明にはない。
func hasStoreNumbers(reply chat.Reply) bool {
	switch reply.Report.(type) {
	case nil:
		return reply.Result != nil
	case forecast.Summary, chat.Calculation:
		return false
	}
	return true
}

// chatResult は、答えの中身を API の形にする。中身がない（断り・聞き返し）なら nil。
func chatResult(reply chat.Reply) (*api.ChatResponse_Result, error) {
	var out api.ChatResponse_Result
	var err error
	switch report := reply.Report.(type) {
	case nil:
		if reply.Result == nil {
			return nil, nil
		}
		err = out.FromSalesResult(httpkit.SalesResult(*reply.Result))
	case analytics.Ranking:
		err = out.FromRankingResult(httpkit.RankingResult(report))
	case analytics.InventoryReport:
		err = out.FromInventoryResult(httpkit.InventoryResult(report))
	case analytics.StockoutReport:
		err = out.FromStockoutResult(httpkit.StockoutResult(report))
	case analytics.SpendReport:
		err = out.FromSpendResult(httpkit.SpendResult(report))
	case analytics.RepeatReport:
		err = out.FromRepeatResult(httpkit.RepeatResult(report))
	case analytics.EventReport:
		err = out.FromEventDeadlineResult(httpkit.EventResult(report))
	case analytics.SalesChange:
		err = out.FromSalesChangeResult(httpkit.ChangeResult(report))
	case analytics.StockoutRiskReport:
		err = out.FromStockoutRiskResult(httpkit.StockoutRiskResult(report))
	case forecast.Forecast:
		err = out.FromForecastResult(httpkit.ForecastResult(report))
	case forecast.Summary:
		err = out.FromForecastAccuracyResult(httpkit.AccuracyResult(report))
	case chat.Calculation:
		err = out.FromCalculationResult(calculationResult(report))
	case chat.Exploration:
		err = out.FromExplorationResult(explorationResult(report))
	default:
		err = fmt.Errorf("知らない結果の型です: %T", report)
	}
	return &out, err
}

// calculationResult は、計算方法の説明を API の形にする。
func calculationResult(calculation chat.Calculation) api.CalculationResult {
	response := api.CalculationResult{
		Kind:       api.Calculation,
		Conditions: make([]api.CalculationCondition, len(calculation.Conditions)),
		DataPeriod: httpkit.Period(calculation.DataFrom, calculation.DataTo),
	}
	for i, condition := range calculation.Conditions {
		response.Conditions[i] = api.CalculationCondition{Label: condition.Label, Value: condition.Value}
	}
	if !calculation.UpdatedOn.IsZero() {
		response.UpdatedOn = &openapi_types.Date{Time: calculation.UpdatedOn}
	}
	return response
}
