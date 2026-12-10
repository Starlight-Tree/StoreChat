package server

import (
	"errors"
	"log"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"storechat/internal/api"
	"storechat/internal/chat"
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

	response := api.ChatResponse{Outcome: api.ChatOutcome(reply.Outcome), Message: reply.Message}
	if reply.Result != nil {
		var result api.ChatResponse_Result
		if err := result.FromSalesResult(salesResult(*reply.Result)); err != nil {
			internalError(c, err)
			return
		}
		response.Result = &result
	}
	c.JSON(http.StatusOK, response)
}
