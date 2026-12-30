package http

import (
	"context"
	"errors"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

// noTrend は、在庫と予測がそろわず、在庫の推移を出せないときの文。
const noTrend = "在庫の推移を出せません。在庫と予測が、まだそろっていません。"

// GetInventoryStockTrend は GET /inventory/stock-trend（docs/adr/0065-stock-trend.md）。
func (h *Handlers) GetInventoryStockTrend(ctx context.Context, request api.GetInventoryStockTrendRequestObject) (api.GetInventoryStockTrendResponseObject, error) {
	trend, err := h.sales.StockTrend(httpkit.RequestContext(ctx), int(request.Params.StoreId), int(request.Params.ProductId))
	switch {
	case errors.Is(err, access.ErrForbidden):
		return api.GetInventoryStockTrend403JSONResponse{ForbiddenJSONResponse: httpkit.OutOfScope()}, nil
	case errors.Is(err, analytics.ErrNoItem):
		return api.GetInventoryStockTrend404JSONResponse{Code: api.ErrorCodeNotFound, Message: "その店舗と商品の在庫はありません。"}, nil
	case errors.Is(err, analytics.ErrNoOutlook):
		return api.GetInventoryStockTrend404JSONResponse{Code: api.ErrorCodeNotFound, Message: noTrend}, nil
	case err != nil:
		return nil, err
	}
	return api.GetInventoryStockTrend200JSONResponse(httpkit.TrendResult(trend)), nil
}

// GetInventoryStoreTrends は GET /inventory/store-trends（docs/adr/0092-stock-trend-stores.md）。
func (h *Handlers) GetInventoryStoreTrends(ctx context.Context, request api.GetInventoryStoreTrendsRequestObject) (api.GetInventoryStoreTrendsResponseObject, error) {
	trends, err := h.sales.StoreTrends(httpkit.RequestContext(ctx), int(request.Params.ProductId))
	switch {
	case errors.Is(err, analytics.ErrNoItem):
		return api.GetInventoryStoreTrends404JSONResponse{Code: api.ErrorCodeNotFound, Message: "その商品の在庫はありません。"}, nil
	case errors.Is(err, analytics.ErrNoOutlook):
		return api.GetInventoryStoreTrends404JSONResponse{Code: api.ErrorCodeNotFound, Message: noTrend}, nil
	case err != nil:
		return nil, err
	}
	result := api.StoreTrendsResult{Stores: make([]api.StockTrendResult, 0, len(trends))}
	for _, trend := range trends {
		result.Stores = append(result.Stores, httpkit.TrendResult(trend))
	}
	return api.GetInventoryStoreTrends200JSONResponse(result), nil
}
