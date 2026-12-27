// Package http は、ログインの入口（POST /login）。docs/adr/0029-identity-platform-login.md、docs/adr/0033-feature-entrances.md。
package http

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	openapi_types "github.com/oapi-codegen/runtime/types"

	"storechat/internal/access"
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
	DisplayNameOf(ctx context.Context, email string) (string, error)
	RoleOf(ctx context.Context, email string) (string, error)
	SetDisplayName(ctx context.Context, userID int, name string) error
}

// Platform は、ログインの基盤（Identity Platform）での確認。
type Platform interface {
	Verify(ctx context.Context, idToken string) (auth.Identity, error)
	SessionCookie(ctx context.Context, idToken string) (string, time.Time, error)
}

// Handlers は、ログインの入口。
type Handlers struct {
	users     Users
	platform  Platform
	attempts  *auth.Attempts   // ログインの試行の数
	reviewers access.Reviewers // 調べた質問を採用できる人（docs/adr/0075-adopted-queries.md）
}

// New は、ログインの入口を作る。loginsPerMinute は、全体のログインの上限（1 分あたり）。0 なら、既定の値（docs/adr/0025-login-global-limit.md）。
func New(users Users, platform Platform, loginsPerMinute int, reviewers access.Reviewers) *Handlers {
	attempts := auth.NewAttempts(time.Now)
	attempts.SetOverallLimit(loginsPerMinute)
	return &Handlers{users: users, platform: platform, attempts: attempts, reviewers: reviewers}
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
	displayName, err := h.users.DisplayNameOf(ctx, identity.Email)
	if err != nil {
		return nil, err
	}
	role, err := h.users.RoleOf(ctx, identity.Email)
	if err != nil {
		return nil, err
	}
	cookie, expiresAt, err := h.platform.SessionCookie(ctx, idToken)
	if err != nil {
		return nil, err
	}
	return api.Login200JSONResponse{Token: cookie, Email: openapi_types.Email(identity.Email), DisplayName: displayName,
		Role: api.LoginResponseRole(role), CanReview: role == access.RoleHQ && h.reviewers.Has(identity.Email), SignIn: api.LoginResponseSignIn(identity.SignIn), ExpiresAt: expiresAt}, nil
}

// maxDisplayName は、表示名の最大の文字数（docs/adr/0049-display-name.md）。
const maxDisplayName = 50

// UpdateDisplayName は PUT /me/display-name（docs/adr/0049-display-name.md）。変えるのは、ログインした本人の名前だけ。
func (h *Handlers) UpdateDisplayName(ctx context.Context, request api.UpdateDisplayNameRequestObject) (api.UpdateDisplayNameResponseObject, error) {
	ctx = httpkit.RequestContext(ctx)
	invalid := api.UpdateDisplayName400JSONResponse{BadRequestJSONResponse: httpkit.InvalidRequest()}
	if request.Body == nil {
		return invalid, nil
	}
	name, ok := cleanDisplayName(request.Body.DisplayName)
	if !ok {
		return invalid, nil
	}
	err := h.users.SetDisplayName(ctx, httpkit.UserID(ctx), name)
	if errors.Is(err, auth.ErrDisplayNameLocked) {
		return api.UpdateDisplayName403JSONResponse{Code: api.ErrorCodeForbidden, Message: "このアカウントの表示名は、変えられません。"}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.UpdateDisplayName204Response{}, nil
}

// cleanDisplayName は、前後の空白を除いて、1〜50 文字で、制御文字がないかを確かめる。
func cleanDisplayName(value string) (string, bool) {
	name := strings.TrimSpace(value)
	if n := utf8.RuneCountInString(name); n < 1 || n > maxDisplayName {
		return "", false
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", false
		}
	}
	return name, true
}
