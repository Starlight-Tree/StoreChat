package server

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"storechat/internal/api"
	"storechat/internal/domain/access"
	"storechat/internal/domain/analytics"
)

const defaultRankingSize = 10 // openapi.yaml の n

// GetSalesRanking は GET /sales/ranking。
func (h *handlers) GetSalesRanking(c *gin.Context, params api.GetSalesRankingParams) {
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
		badRequest(c)
		return
	}
	if err != nil {
		internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, rankingResult(ranking))
}

// GetInventory は GET /inventory。
func (h *handlers) GetInventory(c *gin.Context, params api.GetInventoryParams) {
	month, ok := parseMonth(params.Month)
	if !ok {
		badRequest(c)
		return
	}
	report, err := h.sales.Inventory(c.Request.Context(), month)
	if err != nil {
		internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, inventoryResult(report))
}

// GetStockouts は GET /inventory/stockouts。
func (h *handlers) GetStockouts(c *gin.Context, params api.GetStockoutsParams) {
	month, ok := parseMonth(params.Month)
	if !ok {
		badRequest(c)
		return
	}
	report, err := h.sales.Stockouts(c.Request.Context(), month)
	if err != nil {
		internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, stockoutResult(report))
}

// GetSpend は GET /customers/spend。
func (h *handlers) GetSpend(c *gin.Context, params api.GetSpendParams) {
	month, ok := parseMonth(params.Month)
	if !ok {
		badRequest(c)
		return
	}
	report, err := h.sales.Spend(c.Request.Context(), month)
	if err != nil {
		internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, spendResult(report))
}

// GetRepeat は GET /customers/repeat。
func (h *handlers) GetRepeat(c *gin.Context, params api.GetRepeatParams) {
	month, ok := parseMonth(params.Month)
	if !ok {
		badRequest(c)
		return
	}
	report, err := h.sales.Repeat(c.Request.Context(), month)
	if errors.Is(err, access.ErrForbidden) {
		forbidden(c)
		return
	}
	if err != nil {
		internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, repeatResult(report))
}

const monthLayout = "2006-01"

// parseMonth は「2026-11」を読む。指定がなければ nil。形が違えば false。
func parseMonth(value *string) (*time.Time, bool) {
	if value == nil {
		return nil, true
	}
	month, err := time.Parse(monthLayout, *value)
	if err != nil {
		return nil, false
	}
	return &month, true
}

func period(from, to time.Time) api.Period {
	return api.Period{From: openapi_types.Date{Time: from}, To: openapi_types.Date{Time: to}}
}

func rankingResult(ranking analytics.Ranking) api.RankingResult {
	products := func(ranked []analytics.RankedProduct) []api.RankedProduct {
		out := make([]api.RankedProduct, 0, len(ranked))
		for _, product := range ranked {
			out = append(out, api.RankedProduct{
				ProductId: int32(product.ProductID), ProductName: product.ProductName, SalesAmount: product.SalesAmount,
			})
		}
		return out
	}
	return api.RankingResult{
		Kind:   api.Ranking,
		Period: period(ranking.From, ranking.To),
		Top:    products(ranking.Top),
		Bottom: products(ranking.Bottom),
	}
}

func inventoryResult(report analytics.InventoryReport) api.InventoryResult {
	result := api.InventoryResult{Kind: api.Inventory, Month: report.Month.Format(monthLayout), Rows: []api.InventoryRow{}}
	for _, row := range report.Rows {
		result.Rows = append(result.Rows, api.InventoryRow{
			StoreId: int32(row.StoreID), StoreName: row.StoreName, UnitsSold: row.UnitsSold,
			AvgStock: row.AvgStock, Turnover: row.Turnover, SellThrough: row.SellThrough,
		})
	}
	return result
}

func stockoutResult(report analytics.StockoutReport) api.StockoutResult {
	result := api.StockoutResult{Kind: api.Stockouts, Month: report.Month.Format(monthLayout), Rows: []api.StockoutRow{}}
	for _, row := range report.Rows {
		result.Rows = append(result.Rows, api.StockoutRow{
			ProductId: int32(row.ProductID), ProductName: row.ProductName, StockoutDays: int32(row.Days),
		})
	}
	return result
}

func spendResult(report analytics.SpendReport) api.SpendResult {
	result := api.SpendResult{Kind: api.Spend, Month: report.Month.Format(monthLayout), Rows: []api.SpendRow{}}
	for _, row := range report.Rows {
		result.Rows = append(result.Rows, api.SpendRow{
			StoreId: int32(row.StoreID), StoreName: row.StoreName, Customers: row.Customers,
			SalesAmount: row.SalesAmount, AvgSpend: row.AvgSpend,
		})
	}
	return result
}

func repeatResult(report analytics.RepeatReport) api.RepeatResult {
	result := api.RepeatResult{Kind: api.Repeat, Month: report.Month.Format(monthLayout), Rows: []api.RepeatRow{}}
	for _, row := range report.Rows {
		result.Rows = append(result.Rows, api.RepeatRow{
			RegionId: int32(row.RegionID), RegionName: row.RegionName,
			VisitingMembers: int32(row.VisitingMembers), RepeatMembers: int32(row.RepeatMembers), RepeatRate: row.Rate,
		})
	}
	return result
}
