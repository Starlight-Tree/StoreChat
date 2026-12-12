package server

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"storechat/internal/api"
)

// GetCatalog は GET /catalog。
func (h *handlers) GetCatalog(c *gin.Context) {
	fail(c, http.StatusNotImplemented, api.ErrorCodeInternal, "まだ作っていません。")
}

// PostGuide は POST /guide。
func (h *handlers) PostGuide(c *gin.Context) {
	fail(c, http.StatusNotImplemented, api.ErrorCodeInternal, "まだ作っていません。")
}
