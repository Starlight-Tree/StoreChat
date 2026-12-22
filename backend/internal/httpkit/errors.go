// Package httpkit は、機能ごとの入口（<機能>/http）と、入口の組み立て（internal/http）が共通で使うもの。
// エラーの返し方、ログインした人の番号の受け渡し、集計・予測の結果を API の型にする変換
// （docs/adr/0033-feature-entrances.md）。
package httpkit

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"storechat/internal/http/api"
)

// Fail は、エラーを返して、あとの処理を止める。
func Fail(c *gin.Context, status int, code api.ErrorCode, message string) {
	c.AbortWithStatusJSON(status, api.Error{Code: code, Message: message})
}

// InvalidRequest は、送った内容の誤り（400）の本文。型付きの入口が返す。
func InvalidRequest() api.BadRequestJSONResponse {
	return api.BadRequestJSONResponse{Code: api.ErrorCodeInvalidRequest, Message: "送った内容に誤りがあります。"}
}

// OutOfScope は、担当の店舗の外を見ようとしたこと（403）の本文。型付きの入口が返す。
func OutOfScope() api.ForbiddenJSONResponse {
	return api.ForbiddenJSONResponse{Code: api.ErrorCodeForbidden, Message: "見られるのは、担当の店舗のデータだけです。"}
}

// Forbidden は、その役割では使えないこと（403）を返す。
func Forbidden(c *gin.Context, message string) {
	Fail(c, http.StatusForbidden, api.ErrorCodeForbidden, message)
}

// BadRequest は、送った内容の誤り（400）を返す。
func BadRequest(c *gin.Context) {
	body := InvalidRequest()
	Fail(c, http.StatusBadRequest, body.Code, body.Message)
}

// Unauthorized は、ログインが要ること（401）を返す。
func Unauthorized(c *gin.Context) {
	Fail(c, http.StatusUnauthorized, api.ErrorCodeUnauthorized, "ログインが必要です。")
}

// InternalFailure は、サーバーの失敗（500）を返す。
func InternalFailure(c *gin.Context) {
	Fail(c, http.StatusInternalServerError, api.ErrorCodeInternal, "エラーが起きました。")
}

// InternalError は、理由をログにだけ出し、利用者には返さずに、サーバーの失敗（500）を返す。
func InternalError(c *gin.Context, err error) {
	slog.ErrorContext(c.Request.Context(), "要求の処理に失敗しました", "error", err)
	InternalFailure(c)
}

// RequestContext は、型付きの入口に渡る context（Gin の要求）から、要求の context を返す。
// Gin の要求は使い回されるので、DB などの呼び出しには渡さない。
func RequestContext(ctx context.Context) context.Context {
	if c, ok := ctx.(*gin.Context); ok {
		return c.Request.Context()
	}
	return ctx
}

// Accepts は、要求の Accept に mediaType があるか（「application/pdf」など。引数の q は見ない）。
// Accept は OpenAPI の引数にできないので、型付きの入口からは、ここで読む。
func Accepts(ctx context.Context, mediaType string) bool {
	c, ok := ctx.(*gin.Context)
	if !ok {
		return false
	}
	for _, part := range strings.Split(c.GetHeader("Accept"), ",") {
		media, _, _ := strings.Cut(part, ";")
		if strings.EqualFold(strings.TrimSpace(media), mediaType) {
			return true
		}
	}
	return false
}

type userKey struct{}

// SetUserID は、ログインした人の番号を、この要求の context に覚えさせる。
func SetUserID(c *gin.Context, id int) {
	c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), userKey{}, id))
}

// UserID は、この要求でログインした人の番号。
func UserID(ctx context.Context) int {
	id, _ := ctx.Value(userKey{}).(int)
	return id
}
