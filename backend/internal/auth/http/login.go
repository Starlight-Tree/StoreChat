// Package http は、ログインの入口（POST /login）。docs/adr/0029-identity-platform-login.md、docs/adr/0033-feature-entrances.md。
package http

import (
	"context"
	"errors"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"storechat/internal/auth"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

// 入口が使う部品。使う側のここで、必要な操作だけを宣言する。

// Users は、ログインを許可したユーザー。
type Users interface {
	UserOf(ctx context.Context, email string) (userID int, signIn string, err error)
	Register(ctx context.Context, email string) (signIn string, err error)
	RecordLogin(ctx context.Context, email string) error
}

// Platform は、ログインの基盤（Identity Platform）での確認。
type Platform interface {
	Verify(ctx context.Context, idToken string) (auth.Identity, error)
	SessionCookie(ctx context.Context, idToken string) (string, time.Time, error)
}

// Handlers は、ログインの入口。
type Handlers struct {
	users    Users
	platform Platform
	attempts *auth.Attempts // ログインの試行の数
}

// New は、ログインの入口を作る。loginsPerMinute は、全体のログインの上限（1 分あたり）。0 なら、既定の値（docs/adr/0025-login-global-limit.md）。
func New(users Users, platform Platform, loginsPerMinute int) *Handlers {
	attempts := auth.NewAttempts(time.Now)
	attempts.SetOverallLimit(loginsPerMinute)
	return &Handlers{users: users, platform: platform, attempts: attempts}
}

// Login は POST /login（docs/adr/0029-identity-platform-login.md）。
func (h *Handlers) Login(ctx context.Context, request api.LoginRequestObject) (api.LoginResponseObject, error) {
	ctx = httpkit.RequestContext(ctx)
	if request.Body == nil || request.Body.IdToken == "" {
		return api.Login400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}, nil
	}
	idToken := request.Body.IdToken
	// 毎回違う ID トークンで送られても、Identity Platform への問い合わせが詰まらないように、確かめる前に全体の数を見る
	if !h.attempts.AllowOverall() {
		return api.Login429JSONResponse{Code: api.ErrorCodeTooManyRequests, Message: "ログインが集まっています。1 分ほど待ってください。"}, nil
	}
	rejected := api.Login401JSONResponse{Code: api.ErrorCodeInvalidCredentials, Message: "このアカウントでは、ログインできません。"}
	identity, err := h.platform.Verify(ctx, idToken)
	if errors.Is(err, auth.ErrInvalidCredentials) {
		return rejected, nil
	}
	if err != nil {
		return nil, err
	}
	_, signIn, err := h.users.UserOf(ctx, identity.Email)
	if errors.Is(err, auth.ErrUnknownUser) && identity.SignIn == auth.SignInGoogle {
		// 初めての Google アカウントは、本部のユーザーとして登録する。メール・パスワードは、自動では作らない（docs/adr/0030-open-google-login.md）
		signIn, err = h.users.Register(ctx, identity.Email)
	}
	if errors.Is(err, auth.ErrUnknownUser) {
		return rejected, nil
	}
	if err != nil {
		return nil, err
	}
	if signIn != identity.SignIn {
		return rejected, nil
	}
	if err := h.users.RecordLogin(ctx, identity.Email); err != nil {
		return nil, err
	}
	cookie, expiresAt, err := h.platform.SessionCookie(ctx, idToken)
	if err != nil {
		return nil, err
	}
	return api.Login200JSONResponse{Token: cookie, Email: openapi_types.Email(identity.Email),
		SignIn: api.LoginResponseSignIn(identity.SignIn), ExpiresAt: expiresAt}, nil
}
