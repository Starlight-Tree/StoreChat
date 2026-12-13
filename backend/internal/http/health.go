package http

import (
	"context"

	"storechat/internal/http/api"
)

// GetHealth は GET /health。監視が呼ぶ。DB は確かめない（docs/adr/0011-monitoring.md）。
func (h *handlers) GetHealth(context.Context, api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200JSONResponse{Status: api.Ok}, nil
}
