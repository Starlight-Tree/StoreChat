// Package httpkit は、機能ごとの入口（<機能>/http）と、入口の組み立て（internal/http）が共通で使うもの。
// エラーの返し方、ログインした人の番号の受け渡し、集計・予測の結果を API の型にする変換
// （docs/adr/0033-feature-entrances.md）。
package httpkit

import (
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"storechat/internal/http/api"
)

// Fail は、エラーを返して、あとの処理を止める。
func Fail(c *gin.Context, status int, code api.ErrorCode, message string) {
	c.AbortWithStatusJSON(status, api.Error{Code: code, Message: message})
}

// BadRequest は、送った内容の誤り（400）を返す。
func BadRequest(c *gin.Context) {
	Fail(c, http.StatusBadRequest, api.ErrorCodeInvalidRequest, "送った内容に誤りがあります。")
}

// Unauthorized は、ログインが要ること（401）を返す。
func Unauthorized(c *gin.Context) {
	Fail(c, http.StatusUnauthorized, api.ErrorCodeUnauthorized, "ログインが必要です。")
}

// Forbidden は、担当の店舗の外を見ようとしたこと（403）を返す。
func Forbidden(c *gin.Context) {
	Fail(c, http.StatusForbidden, api.ErrorCodeForbidden, "見られるのは、担当の店舗のデータだけです。")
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

const maxBodyBytes = 16 << 10

// ReadJSON は、本文を into に読む。読めなければ false。
func ReadJSON(c *gin.Context, into any) bool {
	body := http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	return json.NewDecoder(body).Decode(into) == nil
}

const userIDKey = "userID"

// SetUserID は、ログインした人の番号を、この要求に覚えさせる。
func SetUserID(c *gin.Context, id int) { c.Set(userIDKey, id) }

// UserID は、この要求でログインした人の番号。
func UserID(c *gin.Context) int { return c.GetInt(userIDKey) }
