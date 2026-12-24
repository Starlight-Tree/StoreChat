package http

import (
	"context"
	"errors"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

// GetInventoryStockTrend は GET /inventory/stock-trend（docs/adr/0065-stock-trend.md）。
func (h *Handlers) GetInventoryStockTrend(ctx context.Context, request api.GetInventoryStockTrendRequestObject) (api.GetInventoryStockTrendResponseObject, error) {
	trend, err := h.sales.StockTrend(httpkit.RequestContext(ctx), int(request.Params.StoreId), int(request.Params.ProductId))
	switch {
	case errors.Is(err, access.ErrForbidden):
		return api.GetInventoryStockTrend403JSONResponse{ForbiddenJSONResponse: httpkit.OutOfScope()}, nil
	case errors.Is(err, analytics.ErrNoItem):
		return api.GetInventoryStockTrend404JSONResponse{Code: api.ErrorCodeNotFound, Message: "その店舗と商品の在庫はありません。"}, nil
	case errors.Is(err, analytics.ErrNoOutlook):
		return api.GetInventoryStockTrend404JSONResponse{Code: api.ErrorCodeNotFound, Message: "在庫の推移を出せません。在庫と予測が、まだそろっていません。"}, nil
	case err != nil:
		return nil, err
	}
	return api.GetInventoryStockTrend200JSONResponse(httpkit.TrendResult(trend)), nil
}
