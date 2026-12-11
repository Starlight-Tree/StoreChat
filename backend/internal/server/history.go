package server

import (
	"context"
	"encoding/json"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"storechat/internal/api"
)

// keep は、返す答えを、見返せるように残す（docs/adr/0015-conversation-history.md）。残せなくても、答えは返す。
func (h *handlers) keep(ctx context.Context, logID int64, response api.ChatResponse) {
	body, err := json.Marshal(response)
	if err == nil {
		// 利用者が待つのをやめても、残す
		err = h.history.SaveReply(context.WithoutCancel(ctx), logID, body)
	}
	if err != nil {
		log.Print(err)
	}
}

// ListConversations は GET /conversations。
func (h *handlers) ListConversations(c *gin.Context) {
	found, err := h.history.Conversations(c.Request.Context(), c.GetInt(userIDKey))
	if err != nil {
		internalError(c, err)
		return
	}
	response := api.ConversationList{Conversations: make([]api.ConversationSummary, len(found))}
	for i, conversation := range found {
		id, err := uuid.Parse(conversation.ID)
		if err != nil {
			internalError(c, err)
			return
		}
		response.Conversations[i] = api.ConversationSummary{
			ConversationId: id, Title: conversation.Title, LastAskedAt: conversation.LastAskedAt,
		}
	}
	c.JSON(http.StatusOK, response)
}

// GetConversation は GET /conversations/{conversation_id}。
func (h *handlers) GetConversation(c *gin.Context, id openapi_types.UUID) {
	found, err := h.history.Conversation(c.Request.Context(), c.GetInt(userIDKey), id.String())
	if err != nil {
		internalError(c, err)
		return
	}
	if len(found) == 0 {
		fail(c, http.StatusNotFound, api.ErrorCodeNotFound, "会話が見つかりません。")
		return
	}
	response := api.Conversation{ConversationId: id, Exchanges: make([]api.Exchange, len(found))}
	for i, exchange := range found {
		response.Exchanges[i].Question = exchange.Question
		if err := json.Unmarshal(exchange.Reply, &response.Exchanges[i].Reply); err != nil {
			internalError(c, err)
			return
		}
	}
	c.JSON(http.StatusOK, response)
}
