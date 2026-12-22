package http

import (
	"context"
	"errors"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

// GetInventoryOutlook は GET /inventory/outlook（docs/adr/0052-stock-outlook.md）。
func (h *Handlers) GetInventoryOutlook(ctx context.Context, request api.GetInventoryOutlookRequestObject) (api.GetInventoryOutlookResponseObject, error) {
	var store *int
	if request.Params.StoreId != nil {
		id := int(*request.Params.StoreId)
		store = &id
	}
	report, err := h.sales.Outlook(httpkit.RequestContext(ctx), store)
	switch {
	case errors.Is(err, access.ErrForbidden):
		return api.GetInventoryOutlook403JSONResponse{ForbiddenJSONResponse: httpkit.OutOfScope()}, nil
	case errors.Is(err, analytics.ErrNoOutlook):
		return api.GetInventoryOutlook404JSONResponse{Code: api.ErrorCodeNotFound, Message: "欠品の見込みを出せません。在庫と予測が、まだそろっていません。"}, nil
	case err != nil:
		return nil, err
	}
	return api.GetInventoryOutlook200JSONResponse(httpkit.OutlookResult(report)), nil
}
