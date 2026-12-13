package server

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"storechat/internal/api"
	"storechat/internal/domain/auth"
)

// Login は POST /login（docs/adr/0029-identity-platform-login.md）。
func (h *handlers) Login(c *gin.Context) {
	var request api.LoginRequest
	if !readJSON(c, &request) || request.IdToken == "" {
		badRequest(c)
		return
	}
	// 毎回違う ID トークンで送られても、Identity Platform への問い合わせが詰まらないように、確かめる前に全体の数を見る
	if !h.attempts.AllowOverall() {
		fail(c, http.StatusTooManyRequests, api.ErrorCodeTooManyRequests, "ログインが集まっています。1 分ほど待ってください。")
		return
	}
	identity, err := h.platform.Verify(c.Request.Context(), request.IdToken)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		fail(c, http.StatusUnauthorized, api.ErrorCodeInvalidCredentials, "このアカウントでは、ログインできません。")
		return
	}
	if err != nil {
		internalError(c, err)
		return
	}
	_, signIn, err := h.users.UserOf(c.Request.Context(), identity.Email)
	if errors.Is(err, auth.ErrUnknownUser) && identity.SignIn == auth.SignInGoogle {
		// 初めての Google アカウントは、本部のユーザーとして登録する。メール・パスワードは、自動では作らない（docs/adr/0030-open-google-login.md）
		signIn, err = h.users.Register(c.Request.Context(), identity.Email)
	}
	if errors.Is(err, auth.ErrUnknownUser) {
		fail(c, http.StatusUnauthorized, api.ErrorCodeInvalidCredentials, "このアカウントでは、ログインできません。")
		return
	}
	if err != nil {
		internalError(c, err)
		return
	}
	if signIn != identity.SignIn {
		fail(c, http.StatusUnauthorized, api.ErrorCodeInvalidCredentials, "このアカウントでは、ログインできません。")
		return
	}
	if err := h.users.RecordLogin(c.Request.Context(), identity.Email); err != nil {
		internalError(c, err)
		return
	}
	cookie, expiresAt, err := h.platform.SessionCookie(c.Request.Context(), request.IdToken)
	if err != nil {
		internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, api.LoginResponse{Token: cookie, Email: openapi_types.Email(identity.Email),
		SignIn: api.LoginResponseSignIn(identity.SignIn), ExpiresAt: expiresAt})
}
