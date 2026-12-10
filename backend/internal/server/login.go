package server

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"storechat/internal/api"
	"storechat/internal/auth"
)

// Login は POST /login。
func (h *handlers) Login(c *gin.Context) {
	var request api.LoginRequest
	if !readJSON(c, &request) || request.Email == "" || request.Password == "" {
		badRequest(c)
		return
	}
	if !h.attempts.Allow(string(request.Email)) {
		fail(c, http.StatusTooManyRequests, api.ErrorCodeTooManyRequests, "ログインに何度も失敗しました。1 分ほど待ってください。")
		return
	}
	userID, err := h.users.Authenticate(c.Request.Context(), string(request.Email), request.Password)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		fail(c, http.StatusUnauthorized, api.ErrorCodeInvalidCredentials, "メールアドレスかパスワードが違います。")
		return
	}
	if err != nil {
		internalError(c, err)
		return
	}
	h.attempts.Succeeded(string(request.Email))
	token, expiresAt, err := h.tokens.Issue(userID)
	if err != nil {
		internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, api.LoginResponse{Token: token, ExpiresAt: expiresAt})
}
