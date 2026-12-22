package http

import (
	"context"
	"errors"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

// GetInventoryReorderPoints は GET /inventory/reorder-points（docs/adr/0053-reorder-point.md）。
func (h *Handlers) GetInventoryReorderPoints(ctx context.Context, request api.GetInventoryReorderPointsRequestObject) (api.GetInventoryReorderPointsResponseObject, error) {
	var store *int
	if request.Params.StoreId != nil {
		id := int(*request.Params.StoreId)
		store = &id
	}
	report, err := h.sales.ReorderPoints(httpkit.RequestContext(ctx), store)
	switch {
	case errors.Is(err, access.ErrForbidden):
		return api.GetInventoryReorderPoints403JSONResponse{ForbiddenJSONResponse: httpkit.OutOfScope()}, nil
	case errors.Is(err, analytics.ErrNoOutlook):
		return api.GetInventoryReorderPoints404JSONResponse{Code: api.ErrorCodeNotFound, Message: "発注点を出せません。在庫と予測が、まだそろっていません。"}, nil
	case err != nil:
		return nil, err
	}
	return api.GetInventoryReorderPoints200JSONResponse(httpkit.ReorderResult(report)), nil
}
