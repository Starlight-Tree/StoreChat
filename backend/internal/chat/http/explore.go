package http

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"storechat/internal/access"
	"storechat/internal/chat"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
	"storechat/internal/usage"
)

// PostChatExplore は POST /chat/explore。用意した集計で答えられずに断った質問を、AI が SQL を書いて調べる
// （docs/adr/0072-bigquery-fallback.md）。答えられたら、会話の履歴の断りも、この答えに替わる。
func (h *Handlers) PostChatExplore(ctx context.Context, input api.PostChatExploreRequestObject) (api.PostChatExploreResponseObject, error) {
	started := time.Now()
	ctx = httpkit.RequestContext(ctx)
	// 本文の読み込みは、必須の項目を確かめない。番号がなければ、ゼロになる
	if input.Body == nil || input.Body.ConversationId == (uuid.UUID{}) || input.Body.AnswerId < 1 {
		return api.PostChatExplore400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	}
	conversation := input.Body.ConversationId
	reply, err := h.chat.Explore(ctx, httpkit.UserID(ctx), conversation.String(), input.Body.AnswerId)
	switch {
	case errors.Is(err, access.ErrForbidden):
		return api.PostChatExplore403JSONResponse{ForbiddenJSONResponse: httpkit.OutOfScope()}, nil
	case errors.Is(err, usage.ErrNoQuestion):
		return api.PostChatExplore404JSONResponse{Code: api.ErrorCodeNotFound, Message: "調べられる質問が見つかりません。"}, nil
	case errors.Is(err, chat.ErrNotExplored):
		slog.WarnContext(ctx, "調べられませんでした", "error", err)
		return api.PostChatExplore502JSONResponse{Code: api.ErrorCodeAiUnavailable, Message: "調べられませんでした。"}, nil
	case err != nil:
		return nil, err
	}
	response, err := h.respond(ctx, conversation, reply, started)
	if err != nil {
		return nil, err
	}
	return api.PostChatExplore200JSONResponse(response), nil
}

// explorationResult は、調べた表を API の形にする。
func explorationResult(found chat.Exploration) api.ExplorationResult {
	columns := make([]api.ExplorationColumn, len(found.Columns))
	for i, column := range found.Columns {
		columns[i] = api.ExplorationColumn{Name: column.Name, Type: api.ExplorationColumnType(column.Kind)}
	}
	result := api.ExplorationResult{Kind: api.Exploration, Period: httpkit.Period(found.From, found.To),
		Columns: columns, Rows: found.Rows, Truncated: found.Truncated, Sql: found.SQL}
	if found.VerifiedQuestion != "" {
		result.VerifiedQuestion = &found.VerifiedQuestion
	}
	return result
}
