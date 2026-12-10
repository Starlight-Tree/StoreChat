package server

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"storechat/internal/api"
)

// まだ作っていない受け口。4-6（集計）と 4-8（チャット）で置き換える

// GetSales は GET /sales。
func (h *handlers) GetSales(c *gin.Context, _ api.GetSalesParams) {
	fail(c, http.StatusNotImplemented, api.ErrorCodeInternal, "まだ使えません。")
}

// PostChat は POST /chat。
func (h *handlers) PostChat(c *gin.Context) {
	fail(c, http.StatusNotImplemented, api.ErrorCodeInternal, "まだ使えません。")
}
