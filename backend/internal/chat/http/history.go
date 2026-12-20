package http

import (
	"context"
	"encoding/json"
	"log/slog"

	"github.com/google/uuid"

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
func (h *Handlers) ListConversations(ctx context.Context, _ api.ListConversationsRequestObject) (api.ListConversationsResponseObject, error) {
	ctx = httpkit.RequestContext(ctx)
	found, err := h.history.Conversations(ctx, httpkit.UserID(ctx))
	if err != nil {
		return nil, err
	}
	response := api.ConversationList{Conversations: make([]api.ConversationSummary, len(found))}
	for i, conversation := range found {
		id, err := uuid.Parse(conversation.ID)
		if err != nil {
			return nil, err
		}
		response.Conversations[i] = api.ConversationSummary{
			ConversationId: id, Title: conversation.Title, LastAskedAt: conversation.LastAskedAt,
		}
	}
	return api.ListConversations200JSONResponse(response), nil
}

// GetConversation は GET /conversations/{conversation_id}。
func (h *Handlers) GetConversation(ctx context.Context, request api.GetConversationRequestObject) (api.GetConversationResponseObject, error) {
	ctx = httpkit.RequestContext(ctx)
	id := request.ConversationId
	found, err := h.history.Conversation(ctx, httpkit.UserID(ctx), id.String())
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return api.GetConversation404JSONResponse{Code: api.ErrorCodeNotFound, Message: "会話が見つかりません。"}, nil
	}
	response := api.Conversation{ConversationId: id, Exchanges: make([]api.Exchange, len(found))}
	for i, exchange := range found {
		response.Exchanges[i].Question = exchange.Question
		response.Exchanges[i].AskedAt = exchange.AskedAt
		if err := json.Unmarshal(exchange.Reply, &response.Exchanges[i].Reply); err != nil {
			return nil, err
		}
		if len(exchange.Steps) == 0 {
			continue
		}
		var steps []api.GuideStep
		if err := json.Unmarshal(exchange.Steps, &steps); err != nil {
			return nil, err
		}
		if len(steps) > 0 {
			response.Exchanges[i].Steps = &steps
		}
	}
	return api.GetConversation200JSONResponse(response), nil
}

// DeleteConversation は DELETE /conversations/{conversation_id}。
func (h *Handlers) DeleteConversation(ctx context.Context, request api.DeleteConversationRequestObject) (api.DeleteConversationResponseObject, error) {
	ctx = httpkit.RequestContext(ctx)
	found, err := h.history.DeleteConversation(ctx, httpkit.UserID(ctx), request.ConversationId.String())
	if err != nil {
		return nil, err
	}
	if !found {
		return api.DeleteConversation404JSONResponse{Code: api.ErrorCodeNotFound, Message: "会話が見つかりません。"}, nil
	}
	return api.DeleteConversation204Response{}, nil
}
