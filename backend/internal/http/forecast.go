package http

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"storechat/internal/access"
	"storechat/internal/forecast"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

// GetForecast は GET /forecasts。
func (h *handlers) GetForecast(c *gin.Context, params api.GetForecastParams) {
	query := forecast.Query{ProductID: int(params.ProductId), HorizonDays: forecast.MaxHorizon}
	if params.StoreId != nil {
		id := int(*params.StoreId)
		query.StoreID = &id
	}
	if params.HorizonDays != nil {
		query.HorizonDays = *params.HorizonDays
	}
	result, err := h.forecasts.Get(c.Request.Context(), query)
	if err != nil {
		forecastError(c, err)
		return
	}
	c.JSON(http.StatusOK, httpkit.ForecastResult(result))
}

// GetForecastAccuracy は GET /forecasts/accuracy。
func (h *handlers) GetForecastAccuracy(c *gin.Context) {
	summary, err := h.forecasts.Summary(c.Request.Context())
	if err != nil {
		forecastError(c, err)
		return
	}
	c.JSON(http.StatusOK, httpkit.AccuracyResult(summary))
}

func forecastError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, access.ErrForbidden):
		httpkit.Forbidden(c)
	case errors.Is(err, forecast.ErrInvalidQuery):
		httpkit.BadRequest(c)
	case errors.Is(err, forecast.ErrNotFound):
		httpkit.Fail(c, http.StatusNotFound, api.ErrorCodeNotFound, "商品か、その予測が見つかりません。")
	default:
		httpkit.InternalError(c, err)
	}
}
