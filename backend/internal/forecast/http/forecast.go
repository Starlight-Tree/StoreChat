// Package http は、予測の入口（GET /forecasts、GET /forecasts/accuracy）。docs/adr/0033-feature-entrances.md。
package http

import (
	"context"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"storechat/internal/access"
	"storechat/internal/forecast"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

// Forecasts は、作ってある予測の読み出し。入口が使う操作だけを、使う側のここで宣言する。
type Forecasts interface {
	Get(ctx context.Context, query forecast.Query) (forecast.Forecast, error)
	Summary(ctx context.Context) (forecast.Summary, error)
}

// Handlers は、予測の入口。
type Handlers struct{ forecasts Forecasts }

// New は、予測の入口を作る。
func New(forecasts Forecasts) *Handlers { return &Handlers{forecasts: forecasts} }

// GetForecast は GET /forecasts。
func (h *Handlers) GetForecast(c *gin.Context, params api.GetForecastParams) {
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
func (h *Handlers) GetForecastAccuracy(c *gin.Context) {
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
