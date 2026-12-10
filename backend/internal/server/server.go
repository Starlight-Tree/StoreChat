// Package server は、API の受け口。型と経路は openapi.yaml から作ったもの（internal/api）。
package server

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"storechat/internal/analytics"
	"storechat/internal/api"
	"storechat/internal/auth"
	"storechat/internal/chat"
)

// Options は、受け口が使う部品。
type Options struct {
	Users  *auth.Users
	Tokens *auth.Tokens
	Sales  *analytics.Sales
	Chat   *chat.Service
}

type handlers struct {
	users  *auth.Users
	tokens *auth.Tokens
	sales  *analytics.Sales
	chat   *chat.Service

	attempts *auth.Attempts // ログインの失敗の回数
}

var _ api.ServerInterface = (*handlers)(nil)

// New は、API の http.Handler を作る。
func New(options Options) http.Handler {
	h := &handlers{users: options.Users, tokens: options.Tokens, sales: options.Sales, chat: options.Chat,
		attempts: auth.NewAttempts(time.Now)}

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
	return router
}

// トークンなしで呼べる経路。ここに無いものは、全部トークンが要る
var publicPaths = map[string]bool{"/login": true, "/health": true}

const userIDKey = "userID"

func (h *handlers) requireToken(c *gin.Context) {
	if publicPaths[c.FullPath()] {
		return
	}
	token, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok {
		unauthorized(c)
		return
	}
	userID, err := h.tokens.Verify(token)
	if err != nil {
		unauthorized(c)
		return
	}
	c.Set(userIDKey, userID)
}
