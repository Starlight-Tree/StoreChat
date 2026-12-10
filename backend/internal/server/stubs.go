package server

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"storechat/internal/api"
)

// まだ作っていない受け口。4-8（チャット）で置き換える

// PostChat は POST /chat。
func (h *handlers) PostChat(c *gin.Context) {
	fail(c, http.StatusNotImplemented, api.ErrorCodeInternal, "まだ使えません。")
}
