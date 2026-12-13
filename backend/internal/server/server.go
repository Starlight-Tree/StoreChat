// Package server は、API の受け口。型と経路は openapi.yaml から作ったもの（internal/api）。
package server

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/api"
	"storechat/internal/auth"
	"storechat/internal/chat"
	"storechat/internal/forecast"
	"storechat/internal/usage"
)

// Options は、受け口が使う部品。
type Options struct {
	Users     *auth.Users
	Platform  *auth.Platform
	Sales     *analytics.Sales
	Forecasts *forecast.Reader
	Chat      *chat.Service
	History   *usage.Ledger // 会話の履歴

	LoginsPerMinute int // 全体のログインの上限（1 分あたり）。0 なら、既定の値（docs/adr/0025-login-global-limit.md）
}

type handlers struct {
	users     *auth.Users
	platform  *auth.Platform
	sales     *analytics.Sales
	forecasts *forecast.Reader
	chat      *chat.Service
	history   *usage.Ledger

	attempts *auth.Attempts // ログインの失敗の回数
}

var _ api.ServerInterface = (*handlers)(nil)

// New は、API の http.Handler を作る。
func New(options Options) http.Handler {
	attempts := auth.NewAttempts(time.Now)
	attempts.SetOverallLimit(options.LoginsPerMinute)
	h := &handlers{users: options.Users, platform: options.Platform, sales: options.Sales, forecasts: options.Forecasts,
		chat: options.Chat, history: options.History, attempts: attempts}

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	// X-Forwarded-For は利用者が書き換えられるので、信用しない
	if err := router.SetTrustedProxies(nil); err != nil {
		panic(err)
	}
	router.Use(gin.Logger(), gin.CustomRecovery(func(c *gin.Context, _ any) { internalFailure(c) }))
	router.Use(h.requireToken)
	api.RegisterHandlersWithOptions(router, h, api.GinServerOptions{
		ErrorHandler: func(c *gin.Context, _ error, _ int) { badRequest(c) },
	})
	registerDocs(router)
	return router
}

// トークンなしで呼べる経路。ここに無いものは、全部トークンが要る
var publicPaths = map[string]bool{"/login": true, "/health": true, "/docs": true, "/openapi.json": true}

const userIDKey = "userID"

func (h *handlers) requireToken(c *gin.Context) {
	if publicPaths[c.FullPath()] {
		return
	}
	cookie, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok {
		unauthorized(c)
		return
	}
	email, err := h.platform.VerifyCookie(c.Request.Context(), cookie)
	if err != nil {
		unauthorized(c)
		return
	}
	userID, _, err := h.users.UserOf(c.Request.Context(), email)
	if errors.Is(err, auth.ErrUnknownUser) {
		unauthorized(c)
		return
	}
	if err != nil {
		internalError(c, err)
		return
	}
	// 役割は、要求のたびに読む。担当の変更が、すぐ効くように
	store, err := h.users.StoreOf(c.Request.Context(), userID)
	if errors.Is(err, auth.ErrUnknownUser) {
		unauthorized(c)
		return
	}
	if err != nil {
		internalError(c, err)
		return
	}
	if store != nil {
		c.Request = c.Request.WithContext(access.Limit(c.Request.Context(), *store))
	}
	c.Set(userIDKey, userID)
}
