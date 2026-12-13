package http

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

const defaultRankingSize = 10 // openapi.yaml の n

// GetSalesRanking は GET /sales/ranking。
func (h *Handlers) GetSalesRanking(c *gin.Context, params api.GetSalesRankingParams) {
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
	ranking, err := h.sales.Rank(c.Request.Context(), query)
	if errors.Is(err, analytics.ErrInvalidQuery) {
		httpkit.BadRequest(c)
		return
	}
	if err != nil {
		httpkit.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, httpkit.RankingResult(ranking))
}

// GetInventory は GET /inventory。
func (h *Handlers) GetInventory(c *gin.Context, params api.GetInventoryParams) {
	month, ok := parseMonth(params.Month)
	if !ok {
		httpkit.BadRequest(c)
		return
	}
	report, err := h.sales.Inventory(c.Request.Context(), month)
	if err != nil {
		httpkit.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, httpkit.InventoryResult(report))
}

// GetStockouts は GET /inventory/stockouts。
func (h *Handlers) GetStockouts(c *gin.Context, params api.GetStockoutsParams) {
	month, ok := parseMonth(params.Month)
	if !ok {
		httpkit.BadRequest(c)
		return
	}
	report, err := h.sales.Stockouts(c.Request.Context(), month)
	if err != nil {
		httpkit.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, httpkit.StockoutResult(report))
}

// GetSpend は GET /customers/spend。
func (h *Handlers) GetSpend(c *gin.Context, params api.GetSpendParams) {
	month, ok := parseMonth(params.Month)
	if !ok {
		httpkit.BadRequest(c)
		return
	}
	report, err := h.sales.Spend(c.Request.Context(), month)
	if err != nil {
		httpkit.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, httpkit.SpendResult(report))
}

// GetRepeat は GET /customers/repeat。
func (h *Handlers) GetRepeat(c *gin.Context, params api.GetRepeatParams) {
	month, ok := parseMonth(params.Month)
	if !ok {
		httpkit.BadRequest(c)
		return
	}
	report, err := h.sales.Repeat(c.Request.Context(), month)
	if errors.Is(err, access.ErrForbidden) {
		httpkit.Forbidden(c)
		return
	}
	if err != nil {
		httpkit.InternalError(c, err)
		return
	}
	c.JSON(http.StatusOK, httpkit.RepeatResult(report))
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
