package http

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"storechat/internal/http/api"
)

// GetHealth は GET /health。監視が呼ぶ。DB は確かめない（docs/adr/0011-monitoring.md）。
func (h *handlers) GetHealth(c *gin.Context) {
	c.JSON(http.StatusOK, api.Health{Status: api.Ok})
}
