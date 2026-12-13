package server

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"storechat/internal/api"
	"storechat/internal/domain/access"
	"storechat/internal/domain/forecast"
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
	c.JSON(http.StatusOK, forecastResult(result))
}

// GetForecastAccuracy は GET /forecasts/accuracy。
func (h *handlers) GetForecastAccuracy(c *gin.Context) {
	summary, err := h.forecasts.Summary(c.Request.Context())
	if err != nil {
		forecastError(c, err)
		return
	}
	c.JSON(http.StatusOK, accuracyResult(summary))
}

func forecastError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, access.ErrForbidden):
		forbidden(c)
	case errors.Is(err, forecast.ErrInvalidQuery):
		badRequest(c)
	case errors.Is(err, forecast.ErrNotFound):
		fail(c, http.StatusNotFound, api.ErrorCodeNotFound, "商品か、その予測が見つかりません。")
	default:
		internalError(c, err)
	}
}

func forecastResult(result forecast.Forecast) api.ForecastResult {
	response := api.ForecastResult{
		Kind:         api.Forecast,
		Product:      api.Product{ProductId: int32(result.Product.ID), ProductName: result.Product.Name},
		HorizonDays:  len(result.Predictions),
		Method:       result.Method,
		TrainedUntil: openapi_types.Date{Time: result.TrainedUntil},
		Actuals:      make([]api.DailyUnits, 0, len(result.Actuals)),
		Forecasts:    make([]api.DailyForecast, 0, len(result.Predictions)),
	}
	if result.Store != nil {
		response.Store = &api.Store{StoreId: int32(result.Store.ID), StoreName: result.Store.Name}
	}
	for _, day := range result.Actuals {
		response.Actuals = append(response.Actuals, api.DailyUnits{Date: openapi_types.Date{Time: day.Date}, Units: day.Units})
	}
	for _, day := range result.Predictions {
		response.Forecasts = append(response.Forecasts,
			api.DailyForecast{Date: openapi_types.Date{Time: day.Date}, PredictedUnits: day.Units})
	}
	if result.Accuracy != nil {
		accuracy := forecastAccuracy(*result.Accuracy)
		response.Accuracy = &accuracy
	}
	return response
}

func forecastAccuracy(accuracy forecast.Accuracy) api.ForecastAccuracy {
	return api.ForecastAccuracy{
		Metric:        api.Rmsse,
		Score:         accuracy.Score,
		BaselineScore: accuracy.BaselineScore,
		Period:        period(accuracy.From, accuracy.To),
	}
}

func accuracyResult(summary forecast.Summary) api.ForecastAccuracyResult {
	return api.ForecastAccuracyResult{
		Kind:           api.ForecastAccuracyResultKindForecastAccuracy,
		Method:         summary.Method,
		Accuracy:       forecastAccuracy(summary.Accuracy),
		Products:       int32(summary.Products),
		BetterProducts: int32(summary.Better),
	}
}
