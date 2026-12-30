// Package http は、集計の入口（売上・ランキング・在庫・欠品・客単価・リピート率）。docs/adr/0033-feature-entrances.md。
package http

import (
	"context"
	"errors"
	"time"

	"storechat/internal/analytics"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

// Sales は、売上・在庫・顧客の集計。入口が使う操作だけを、使う側のここで宣言する。
type Sales interface {
	Total(ctx context.Context, query analytics.Query) (analytics.Result, error)
	Rank(ctx context.Context, query analytics.RankingQuery) (analytics.Ranking, error)
	Inventory(ctx context.Context, month *time.Time) (analytics.InventoryReport, error)
	Stockouts(ctx context.Context, month *time.Time) (analytics.StockoutReport, error)
	Spend(ctx context.Context, month *time.Time) (analytics.SpendReport, error)
	Repeat(ctx context.Context, month *time.Time) (analytics.RepeatReport, error)
	MonthlyReport(ctx context.Context, month *time.Time, storeID *int) (analytics.MonthlyReport, error)
	Outlook(ctx context.Context, storeID *int) (analytics.OutlookReport, error)
	ReorderPoints(ctx context.Context, storeID *int) (analytics.ReorderReport, error)
	StockTrend(ctx context.Context, storeID, productID int) (analytics.StockTrend, error)
	StoreTrends(ctx context.Context, productID int) ([]analytics.StockTrend, error)
	EventDeadlines(ctx context.Context, storeID *int) (analytics.EventReport, error)
}

// Handlers は、集計の入口。
type Handlers struct{ sales Sales }

// New は、集計の入口を作る。
func New(sales Sales) *Handlers { return &Handlers{sales: sales} }

// GetSales は GET /sales。
func (h *Handlers) GetSales(ctx context.Context, request api.GetSalesRequestObject) (api.GetSalesResponseObject, error) {
	params := request.Params
	query := analytics.Query{}
	for _, dimension := range params.GroupBy {
		query.GroupBy = append(query.GroupBy, analytics.Dimension(dimension))
	}
	if params.From != nil {
		query.From = &params.From.Time
	}
	if params.To != nil {
		query.To = &params.To.Time
	}
	if params.Compare != nil {
		query.Compare = analytics.Comparison(*params.Compare)
	}
	if params.ProductIds != nil {
		for _, id := range *params.ProductIds {
			query.ProductIDs = append(query.ProductIDs, int(id))
		}
	}

	result, err := h.sales.Total(httpkit.RequestContext(ctx), query)
	if err != nil {
		return salesFailure(err)
	}
	return api.GetSales200JSONResponse(httpkit.SalesResult(result)), nil
}

// salesFailure は、集計の失敗を返す。指定の誤りと、結果が多すぎるときは 400、ほかは 500。
func salesFailure(err error) (api.GetSalesResponseObject, error) {
	switch {
	case errors.Is(err, analytics.ErrInvalidQuery):
		return api.GetSales400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	case errors.Is(err, analytics.ErrTooManyRows):
		return api.GetSales400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse{
			Code: api.ErrorCodeInvalidRequest, Message: analytics.TooManyRowsMessage}}, nil
	default:
		return nil, err
	}
}
