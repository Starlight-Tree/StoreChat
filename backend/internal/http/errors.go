package http

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"

	"storechat/internal/http/api"
)

func fail(c *gin.Context, status int, code api.ErrorCode, message string) {
	c.AbortWithStatusJSON(status, api.Error{Code: code, Message: message})
}

func badRequest(c *gin.Context) {
	fail(c, http.StatusBadRequest, api.ErrorCodeInvalidRequest, "送った内容に誤りがあります。")
}

func unauthorized(c *gin.Context) {
	fail(c, http.StatusUnauthorized, api.ErrorCodeUnauthorized, "ログインが必要です。")
}

func forbidden(c *gin.Context) {
	fail(c, http.StatusForbidden, api.ErrorCodeForbidden, "見られるのは、担当の店舗のデータだけです。")
}

func internalFailure(c *gin.Context) {
	fail(c, http.StatusInternalServerError, api.ErrorCodeInternal, "エラーが起きました。")
}

// 理由はログにだけ出し、利用者には返さない
func internalError(c *gin.Context, err error) {
	log.Printf("%s %s: %v", c.Request.Method, c.FullPath(), err)
	internalFailure(c)
}

const maxBodyBytes = 16 << 10

// readJSON は、本文を into に読む。読めなければ false。
func readJSON(c *gin.Context, into any) bool {
	body := http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	return json.NewDecoder(body).Decode(into) == nil
}
