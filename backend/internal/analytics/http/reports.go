package http

import (
	"context"
	"errors"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

const defaultRankingSize = 10 // openapi.yaml の n

// GetSalesRanking は GET /sales/ranking。
func (h *Handlers) GetSalesRanking(ctx context.Context, request api.GetSalesRankingRequestObject) (api.GetSalesRankingResponseObject, error) {
	params := request.Params
	query := analytics.RankingQuery{N: defaultRankingSize}
	if params.N != nil {
		query.N = int(*params.N)
	}
	if params.From != nil {
		query.From = &params.From.Time
	}
	if params.To != nil {
		query.To = &params.To.Time
	}
	ranking, err := h.sales.Rank(httpkit.RequestContext(ctx), query)
	if errors.Is(err, analytics.ErrInvalidQuery) {
		return api.GetSalesRanking400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetSalesRanking200JSONResponse(httpkit.RankingResult(ranking)), nil
}

// GetInventory は GET /inventory。
func (h *Handlers) GetInventory(ctx context.Context, request api.GetInventoryRequestObject) (api.GetInventoryResponseObject, error) {
	month, ok := parseMonth(request.Params.Month)
	if !ok {
		return api.GetInventory400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	}
	report, err := h.sales.Inventory(httpkit.RequestContext(ctx), month)
	if err != nil {
		return nil, err
	}
	return api.GetInventory200JSONResponse(httpkit.InventoryResult(report)), nil
}

// GetStockouts は GET /inventory/stockouts。
func (h *Handlers) GetStockouts(ctx context.Context, request api.GetStockoutsRequestObject) (api.GetStockoutsResponseObject, error) {
	month, ok := parseMonth(request.Params.Month)
	if !ok {
		return api.GetStockouts400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	}
	report, err := h.sales.Stockouts(httpkit.RequestContext(ctx), month)
	if err != nil {
		return nil, err
	}
	return api.GetStockouts200JSONResponse(httpkit.StockoutResult(report)), nil
}

// GetSpend は GET /customers/spend。
func (h *Handlers) GetSpend(ctx context.Context, request api.GetSpendRequestObject) (api.GetSpendResponseObject, error) {
	month, ok := parseMonth(request.Params.Month)
	if !ok {
		return api.GetSpend400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	}
	report, err := h.sales.Spend(httpkit.RequestContext(ctx), month)
	if err != nil {
		return nil, err
	}
	return api.GetSpend200JSONResponse(httpkit.SpendResult(report)), nil
}

// GetRepeat は GET /customers/repeat。
func (h *Handlers) GetRepeat(ctx context.Context, request api.GetRepeatRequestObject) (api.GetRepeatResponseObject, error) {
	month, ok := parseMonth(request.Params.Month)
	if !ok {
		return api.GetRepeat400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	}
	report, err := h.sales.Repeat(httpkit.RequestContext(ctx), month)
	if errors.Is(err, access.ErrForbidden) {
		return api.GetRepeat403JSONResponse{ForbiddenJSONResponse: httpkit.OutOfScope()}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetRepeat200JSONResponse(httpkit.RepeatResult(report)), nil
}

// parseMonth は「2026-11」を読む。指定がなければ nil。形が違えば false。
func parseMonth(value *string) (*time.Time, bool) {
	if value == nil {
		return nil, true
	}
	month, err := time.Parse(httpkit.MonthLayout, *value)
	if err != nil {
		return nil, false
	}
	return &month, true
}
