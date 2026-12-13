// Package http は、集計の入口（売上・ランキング・在庫・欠品・客単価・リピート率）。docs/adr/0033-feature-entrances.md。
package http

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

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
}

// Handlers は、集計の入口。
type Handlers struct{ sales Sales }

// New は、集計の入口を作る。
func New(sales Sales) *Handlers { return &Handlers{sales: sales} }

// GetSales は GET /sales。
func (h *Handlers) GetSales(c *gin.Context, params api.GetSalesParams) {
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

	result, err := h.sales.Total(c.Request.Context(), query)
	if err != nil {
		salesFailure(c, err)
		return
	}
	c.JSON(http.StatusOK, httpkit.SalesResult(result))
}

// salesFailure は、集計の失敗を返す。指定の誤りと、結果が多すぎるときは 400、ほかは 500。
func salesFailure(c *gin.Context, err error) {
	switch {
	case errors.Is(err, analytics.ErrInvalidQuery):
		httpkit.BadRequest(c)
	case errors.Is(err, analytics.ErrTooManyRows):
		httpkit.Fail(c, http.StatusBadRequest, api.ErrorCodeInvalidRequest, analytics.TooManyRowsMessage)
	default:
		httpkit.InternalError(c, err)
	}
}
