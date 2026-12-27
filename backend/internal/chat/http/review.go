package http

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"storechat/internal/access"
	"storechat/internal/chat"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
	"storechat/internal/usage"
)

// 調べた質問の一覧と採用（docs/adr/0075-adopted-queries.md）。ほかの人の質問の文が出るので、採用できる人だけが使える。

func notReviewer() api.NotReviewerJSONResponse {
	return api.NotReviewerJSONResponse{Code: api.ErrorCodeForbidden, Message: "調べた質問を見られるのは、決められたアカウントだけです。"}
}

// ListExplorations は GET /explorations。
func (h *Handlers) ListExplorations(ctx context.Context, _ api.ListExplorationsRequestObject) (api.ListExplorationsResponseObject, error) {
	ctx = httpkit.RequestContext(ctx)
	if !access.CanReview(ctx) {
		return api.ListExplorations403JSONResponse{NotReviewerJSONResponse: notReviewer()}, nil
	}
	found, err := h.reviews.Explorations(ctx)
	if err != nil {
		return nil, err
	}
	list := make([]api.ExplorationReview, len(found))
	for i, one := range found {
		result, err := exploredResult(one)
		if err != nil {
			return nil, err
		}
		list[i] = api.ExplorationReview{AnswerId: one.ID, Question: one.Question, ExploredAt: one.ExploredAt,
			Review: api.ReviewStatus(one.Review), Result: result}
		var blocked chat.NotAdoptable
		if _, err := template(result); errors.As(err, &blocked) {
			reason := string(blocked)
			list[i].BlockedReason = &reason
		}
	}
	return api.ListExplorations200JSONResponse{Explorations: list}, nil
}

// ReviewExploration は PUT /explorations/{answer_id}/review。
func (h *Handlers) ReviewExploration(ctx context.Context, request api.ReviewExplorationRequestObject) (api.ReviewExplorationResponseObject, error) {
	ctx = httpkit.RequestContext(ctx)
	if !access.CanReview(ctx) {
		return api.ReviewExploration403JSONResponse{NotReviewerJSONResponse: notReviewer()}, nil
	}
	if request.Body == nil || request.AnswerId < 1 || !request.Body.Review.Valid() {
		return api.ReviewExploration400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	}
	err := h.review(ctx, request.AnswerId, usage.Review(request.Body.Review))
	var blocked chat.NotAdoptable
	switch {
	case errors.Is(err, usage.ErrNoQuestion):
		return api.ReviewExploration404JSONResponse{Code: api.ErrorCodeNotFound, Message: "調べた質問が見つかりません。"}, nil
	case errors.As(err, &blocked):
		return api.ReviewExploration409JSONResponse{Code: api.ErrorCodeConflict, Message: string(blocked)}, nil
	case errors.Is(err, usage.ErrTooManyAdopted):
		return api.ReviewExploration409JSONResponse{Code: api.ErrorCodeConflict,
			Message: fmt.Sprintf("採用できるのは %d 件までです。使わないものを取り消してください。", usage.MaxAdopted)}, nil
	case err != nil:
		return nil, err
	}
	return api.ReviewExploration204Response{}, nil
}

func (h *Handlers) review(ctx context.Context, id int64, review usage.Review) error {
	switch review {
	case usage.ReviewRejected:
		return h.reviews.Reject(ctx, id)
	case usage.ReviewPending:
		return h.reviews.Reopen(ctx, id)
	}
	found, err := h.reviews.Exploration(ctx, id)
	if err != nil {
		return err
	}
	result, err := exploredResult(found)
	if err != nil {
		return err
	}
	sql, err := template(result)
	if err != nil {
		return err
	}
	return h.reviews.Adopt(ctx, id, sql, httpkit.UserID(ctx))
}

// exploredResult は、残した答え（API の返事の JSON）から、調べた表を読む。
func exploredResult(one usage.Exploration) (api.ExplorationResult, error) {
	var reply struct {
		Result api.ExplorationResult `json:"result"`
	}
	if err := json.Unmarshal(one.Reply, &reply); err != nil {
		return api.ExplorationResult{}, fmt.Errorf("調べた質問 %d の答えを読めません: %w", one.ID, err)
	}
	return reply.Result, nil
}

// template は、調べた表の SQL を、期間を入れ替えられる見本にする。
func template(result api.ExplorationResult) (string, error) {
	answer := chat.Exploration{From: result.Period.From.Time, To: result.Period.To.Time, SQL: result.Sql}
	for _, column := range result.Columns {
		answer.Columns = append(answer.Columns, chat.ExploredColumn{Name: column.Name, Kind: chat.ColumnKind(column.Type)})
	}
	return chat.Template(answer)
}
