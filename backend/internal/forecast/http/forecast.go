// Package http は、予測の入口（GET /forecasts、GET /forecasts/accuracy）。docs/adr/0033-feature-entrances.md。
package http

import (
	"context"
	"errors"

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
func (h *Handlers) GetForecast(ctx context.Context, request api.GetForecastRequestObject) (api.GetForecastResponseObject, error) {
	ctx = httpkit.RequestContext(ctx)
	params := request.Params
	query := forecast.Query{ProductID: int(params.ProductId), HorizonDays: forecast.MaxHorizon}
	if params.StoreId != nil {
		id := int(*params.StoreId)
		query.StoreID = &id
	}
	if params.HorizonDays != nil {
		query.HorizonDays = *params.HorizonDays
	}
	result, err := h.forecasts.Get(ctx, query)
	switch {
	case errors.Is(err, access.ErrForbidden):
		return api.GetForecast403JSONResponse{ForbiddenJSONResponse: httpkit.OutOfScope()}, nil
	case errors.Is(err, forecast.ErrInvalidQuery):
		return api.GetForecast400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	case errors.Is(err, forecast.ErrNotFound):
		return api.GetForecast404JSONResponse{Code: api.ErrorCodeNotFound, Message: notFound}, nil
	case err != nil:
		return nil, err
	}
	return api.GetForecast200JSONResponse(httpkit.ForecastResult(result)), nil
}

const notFound = "商品か、その予測が見つかりません。"

// GetForecastAccuracy は GET /forecasts/accuracy。
func (h *Handlers) GetForecastAccuracy(ctx context.Context, _ api.GetForecastAccuracyRequestObject) (api.GetForecastAccuracyResponseObject, error) {
	summary, err := h.forecasts.Summary(httpkit.RequestContext(ctx))
	switch {
	case errors.Is(err, forecast.ErrNotFound):
		return api.GetForecastAccuracy404JSONResponse{Code: api.ErrorCodeNotFound, Message: notFound}, nil
	case err != nil:
		return nil, err
	}
	return api.GetForecastAccuracy200JSONResponse(httpkit.AccuracyResult(summary)), nil
}
