package http

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/chat"
	"storechat/internal/forecast"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

const maxQuestionLength = 500 // openapi.yaml の ChatRequest

// PostChat は POST /chat。
func (h *handlers) PostChat(c *gin.Context) {
	var request api.ChatRequest
	if !httpkit.ReadJSON(c, &request) || strings.TrimSpace(request.Question) == "" ||
		utf8.RuneCountInString(request.Question) > maxQuestionLength {
		httpkit.BadRequest(c)
		return
	}

	// 会話の番号がなければ、新しい会話にする
	conversation := uuid.New()
	if request.ConversationId != nil {
		conversation = *request.ConversationId
	}
	reply, err := h.chat.AnswerIn(c.Request.Context(), httpkit.UserID(c), conversation.String(), request.Question)
	if errors.Is(err, chat.ErrAIUnavailable) {
		log.Printf("POST /chat: %v", err)
		httpkit.Fail(c, http.StatusBadGateway, api.ErrorCodeAiUnavailable, "いまは答えられません。少し待って、もう一度送ってください。")
		return
	}
	if err != nil {
		httpkit.InternalError(c, err)
		return
	}

	h.respond(c, conversation, reply)
}

// respond は、答えを API の形にして返す。会話の履歴のために、返した答えを残す。チャットとガイドで同じ。
func (h *handlers) respond(c *gin.Context, conversation uuid.UUID, reply chat.Reply) {
	result, err := chatResult(reply)
	if err != nil {
		httpkit.InternalError(c, err)
		return
	}
	response := api.ChatResponse{
		ConversationId: conversation, Outcome: api.ChatOutcome(reply.Outcome), Message: reply.Message, Result: result,
	}
	if store, limited := access.Limited(c.Request.Context()); limited && hasStoreNumbers(reply) {
		response.StoreScope = &api.Store{StoreId: int32(store.ID), StoreName: store.Name}
	}
	if reply.LogID != 0 {
		h.keep(c.Request.Context(), reply.LogID, response)
	}
	c.JSON(http.StatusOK, response)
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
	case forecast.Forecast:
		err = out.FromForecastResult(httpkit.ForecastResult(report))
	case forecast.Summary:
		err = out.FromForecastAccuracyResult(httpkit.AccuracyResult(report))
	case chat.Calculation:
		err = out.FromCalculationResult(calculationResult(report))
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
