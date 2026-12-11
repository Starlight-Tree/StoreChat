package server

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"storechat/internal/analytics"
	"storechat/internal/api"
	"storechat/internal/chat"
	"storechat/internal/forecast"
)

const maxQuestionLength = 500 // openapi.yaml の ChatRequest

// PostChat は POST /chat。
func (h *handlers) PostChat(c *gin.Context) {
	var request api.ChatRequest
	if !readJSON(c, &request) || strings.TrimSpace(request.Question) == "" ||
		utf8.RuneCountInString(request.Question) > maxQuestionLength {
		badRequest(c)
		return
	}

	reply, err := h.chat.Answer(c.Request.Context(), c.GetInt(userIDKey), request.Question)
	if errors.Is(err, chat.ErrAIUnavailable) {
		log.Printf("POST /chat: %v", err)
		fail(c, http.StatusBadGateway, api.ErrorCodeAiUnavailable, "いまは答えられません。少し待って、もう一度送ってください。")
		return
	}
	if err != nil {
		internalError(c, err)
		return
	}

	result, err := chatResult(reply)
	if err != nil {
		internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, api.ChatResponse{Outcome: api.ChatOutcome(reply.Outcome), Message: reply.Message, Result: result})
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
		err = out.FromSalesResult(salesResult(*reply.Result))
	case analytics.Ranking:
		err = out.FromRankingResult(rankingResult(report))
	case analytics.InventoryReport:
		err = out.FromInventoryResult(inventoryResult(report))
	case analytics.StockoutReport:
		err = out.FromStockoutResult(stockoutResult(report))
	case analytics.SpendReport:
		err = out.FromSpendResult(spendResult(report))
	case analytics.RepeatReport:
		err = out.FromRepeatResult(repeatResult(report))
	case forecast.Forecast:
		err = out.FromForecastResult(forecastResult(report))
	case forecast.Summary:
		err = out.FromForecastAccuracyResult(accuracyResult(report))
	default:
		err = fmt.Errorf("知らない結果の型です: %T", report)
	}
	return &out, err
}
