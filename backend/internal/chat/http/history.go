package http

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

// keep は、返す答えを、見返せるように残す（docs/adr/0015-conversation-history.md）。残せなくても、答えは返す。
func (h *Handlers) keep(ctx context.Context, logID int64, response api.ChatResponse) {
	body, err := json.Marshal(response)
	if err == nil {
		// 利用者が待つのをやめても、残す
		err = h.history.SaveReply(context.WithoutCancel(ctx), logID, body)
	}
	if err != nil {
		slog.ErrorContext(ctx, "返した答えを残せません", "error", err)
	}
}

// keepSteps は、ガイドで会話に出した質問の文と選んだものを、見返せるように残す。残せなくても、答えは返す。
func (h *Handlers) keepSteps(ctx context.Context, logID int64, steps []api.GuideStep) {
	body, err := json.Marshal(steps)
	if err == nil {
		err = h.history.SaveSteps(context.WithoutCancel(ctx), logID, body)
	}
	if err != nil {
		slog.ErrorContext(ctx, "ガイドで選んだものを残せません", "error", err)
	}
}

// ListConversations は GET /conversations。
func (h *Handlers) ListConversations(c *gin.Context) {
	found, err := h.history.Conversations(c.Request.Context(), httpkit.UserID(c))
	if err != nil {
		httpkit.InternalError(c, err)
		return
	}
	response := api.ConversationList{Conversations: make([]api.ConversationSummary, len(found))}
	for i, conversation := range found {
		id, err := uuid.Parse(conversation.ID)
		if err != nil {
			httpkit.InternalError(c, err)
			return
		}
		response.Conversations[i] = api.ConversationSummary{
			ConversationId: id, Title: conversation.Title, LastAskedAt: conversation.LastAskedAt,
		}
	}
	c.JSON(http.StatusOK, response)
}

// GetConversation は GET /conversations/{conversation_id}。
func (h *Handlers) GetConversation(c *gin.Context, id openapi_types.UUID) {
	found, err := h.history.Conversation(c.Request.Context(), httpkit.UserID(c), id.String())
	if err != nil {
		httpkit.InternalError(c, err)
		return
	}
	if len(found) == 0 {
		httpkit.Fail(c, http.StatusNotFound, api.ErrorCodeNotFound, "会話が見つかりません。")
		return
	}
	response := api.Conversation{ConversationId: id, Exchanges: make([]api.Exchange, len(found))}
	for i, exchange := range found {
		response.Exchanges[i].Question = exchange.Question
		if err := json.Unmarshal(exchange.Reply, &response.Exchanges[i].Reply); err != nil {
			httpkit.InternalError(c, err)
			return
		}
		if len(exchange.Steps) == 0 {
			continue
		}
		var steps []api.GuideStep
		if err := json.Unmarshal(exchange.Steps, &steps); err != nil {
			httpkit.InternalError(c, err)
			return
		}
		if len(steps) > 0 {
			response.Exchanges[i].Steps = &steps
		}
	}
	c.JSON(http.StatusOK, response)
}
