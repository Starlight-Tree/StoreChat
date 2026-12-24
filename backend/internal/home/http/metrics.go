// Package http は、最初の画面の入口（GET・PUT /me/home-metrics）。docs/adr/0068-home-briefing.md、docs/adr/0033-feature-entrances.md。
// 読むのも覚え直すのも、ログインした本人の分だけ。
package http

import (
	"context"

	"storechat/internal/home"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

// Store は、その人の追っている指標。入口が使う操作だけを、使う側のここで宣言する。
type Store interface {
	MetricsOf(ctx context.Context, userID int) ([]string, error)
	SetMetrics(ctx context.Context, userID int, metrics []string) error
}

// Handlers は、最初の画面の入口。
type Handlers struct{ store Store }

// New は、最初の画面の入口を作る。
func New(store Store) *Handlers { return &Handlers{store: store} }

// GetHomeMetrics は GET /me/home-metrics。覚えていなければ、初めの 4 つ。
func (h *Handlers) GetHomeMetrics(ctx context.Context, _ api.GetHomeMetricsRequestObject) (api.GetHomeMetricsResponseObject, error) {
	ctx = httpkit.RequestContext(ctx)
	names, err := h.store.MetricsOf(ctx, httpkit.UserID(ctx))
	if err != nil {
		return nil, err
	}
	metrics := make([]api.HomeMetric, 0, len(names))
	for _, name := range names {
		metrics = append(metrics, api.HomeMetric(name))
	}
	return api.GetHomeMetrics200JSONResponse{Metrics: metrics}, nil
}

// UpdateHomeMetrics は PUT /me/home-metrics。1〜4 個で、知っている名前だけ、重複がないときだけ覚える。
func (h *Handlers) UpdateHomeMetrics(ctx context.Context, request api.UpdateHomeMetricsRequestObject) (api.UpdateHomeMetricsResponseObject, error) {
	ctx = httpkit.RequestContext(ctx)
	invalid := api.UpdateHomeMetrics400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}
	if request.Body == nil {
		return invalid, nil
	}
	names := make([]string, 0, len(request.Body.Metrics))
	for _, metric := range request.Body.Metrics {
		names = append(names, string(metric))
	}
	if !home.Valid(names) {
		return invalid, nil
	}
	if err := h.store.SetMetrics(ctx, httpkit.UserID(ctx), names); err != nil {
		return nil, err
	}
	return api.UpdateHomeMetrics204Response{}, nil
}
