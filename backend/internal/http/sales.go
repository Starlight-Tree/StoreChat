package http

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"storechat/internal/analytics"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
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
