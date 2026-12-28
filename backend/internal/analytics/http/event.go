package http

import (
	"context"
	"errors"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

// GetInventoryEventDeadlines は GET /inventory/event-deadlines（docs/adr/0079-event-order-deadline.md）。
func (h *Handlers) GetInventoryEventDeadlines(ctx context.Context, request api.GetInventoryEventDeadlinesRequestObject) (api.GetInventoryEventDeadlinesResponseObject, error) {
	report, err := h.sales.EventDeadlines(httpkit.RequestContext(ctx), storeParam(request.Params.StoreId))
	switch {
	case errors.Is(err, access.ErrForbidden):
		return api.GetInventoryEventDeadlines403JSONResponse{ForbiddenJSONResponse: httpkit.OutOfScope()}, nil
	case errors.Is(err, analytics.ErrNoOutlook):
		return api.GetInventoryEventDeadlines404JSONResponse{Code: api.ErrorCodeNotFound, Message: "行事の発注の期限を出せません。在庫と予測が、まだそろっていません。"}, nil
	case err != nil:
		return nil, err
	}
	return api.GetInventoryEventDeadlines200JSONResponse(httpkit.EventResult(report)), nil
}
