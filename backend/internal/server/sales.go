package server

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"storechat/internal/api"
	"storechat/internal/domain/analytics"
)

// GetSales は GET /sales。
func (h *handlers) GetSales(c *gin.Context, params api.GetSalesParams) {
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
	c.JSON(http.StatusOK, salesResult(result))
}

// salesFailure は、集計の失敗を返す。指定の誤りと、結果が多すぎるときは 400、ほかは 500。
func salesFailure(c *gin.Context, err error) {
	switch {
	case errors.Is(err, analytics.ErrInvalidQuery):
		badRequest(c)
	case errors.Is(err, analytics.ErrTooManyRows):
		fail(c, http.StatusBadRequest, api.ErrorCodeInvalidRequest, analytics.TooManyRowsMessage)
	default:
		internalError(c, err)
	}
}

// salesResult は、集計の結果を API の形にする。
func salesResult(result analytics.Result) api.SalesResult {
	response := api.SalesResult{
		Kind:   api.Sales,
		Metric: api.SalesAmount,
		Period: period(result.From, result.To),
		Rows:   make([]api.SalesRow, 0, len(result.Rows)),
	}
	if result.Compare != "" {
		comparison, compared := api.Comparison(result.Compare), period(result.CompareFrom, result.CompareTo)
		response.Compare, response.ComparePeriod = &comparison, &compared
	}
	for _, dimension := range result.GroupBy {
		response.GroupBy = append(response.GroupBy, api.SalesDimension(dimension))
	}
	for _, row := range result.Rows {
		out := api.SalesRow{SalesAmount: row.SalesAmount, CompareAmount: row.CompareAmount, Ratio: row.Ratio}
		if row.Hour != 0 {
			hour := int32(row.Hour)
			out.Hour = &hour
		}
		if row.Month != "" {
			out.Month = &row.Month
		}
		if row.StoreID != 0 {
			id := int32(row.StoreID)
			out.StoreId = &id
			out.StoreName = &row.StoreName
		}
		if row.RegionID != 0 {
			id := int32(row.RegionID)
			out.RegionId = &id
			out.RegionName = &row.RegionName
		}
		if row.CategoryID != 0 {
			id := int32(row.CategoryID)
			out.CategoryId = &id
			out.CategoryName = &row.CategoryName
		}
		if row.ProductID != 0 {
			id := int32(row.ProductID)
			out.ProductId = &id
			out.ProductName = &row.ProductName
		}
		response.Rows = append(response.Rows, out)
	}
	return response
}
