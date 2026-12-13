// Package http は、API の入口。全機能を組み立てる唯一の場所（docs/adr/0032-feature-modules.md）。
// 型と経路は openapi.yaml から作ったもの（http/api）。各機能のルートだけを使い、子フォルダ（postgres など）は使わない。
package http

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"

	"storechat/internal/auth"
	"storechat/internal/chat"
	"storechat/internal/forecast"
	"storechat/internal/usage"
)

// 受け口が使う部品。使う側のここで、必要な操作だけを宣言する（実装は auth・analytics などにある）。
// 受け口は、実装の型を知らない。差し替えるときは、Options に渡すものを替えるだけ。

// Users は、ログインした人の登録と、担当の店舗。
type Users interface {
	UserOf(ctx context.Context, email string) (userID int, signIn string, err error)
	StoreOf(ctx context.Context, userID int) (*access.Store, error)
	Register(ctx context.Context, email string) (signIn string, err error)
	RecordLogin(ctx context.Context, email string) error
}

// Platform は、ログインの基盤（Identity Platform）での確認。
type Platform interface {
	Verify(ctx context.Context, idToken string) (auth.Identity, error)
	SessionCookie(ctx context.Context, idToken string) (string, time.Time, error)
	VerifyCookie(ctx context.Context, cookie string) (string, error)
}

// Sales は、売上・在庫・顧客の集計。
type Sales interface {
	Catalog(ctx context.Context) (analytics.Catalog, error)
	Total(ctx context.Context, query analytics.Query) (analytics.Result, error)
	Rank(ctx context.Context, query analytics.RankingQuery) (analytics.Ranking, error)
	Inventory(ctx context.Context, month *time.Time) (analytics.InventoryReport, error)
	Stockouts(ctx context.Context, month *time.Time) (analytics.StockoutReport, error)
	Spend(ctx context.Context, month *time.Time) (analytics.SpendReport, error)
	Repeat(ctx context.Context, month *time.Time) (analytics.RepeatReport, error)
}

// Forecasts は、作ってある予測の読み出し。
type Forecasts interface {
	Get(ctx context.Context, query forecast.Query) (forecast.Forecast, error)
	Summary(ctx context.Context) (forecast.Summary, error)
}

// Chat は、質問への答えと、ガイドの答え。
type Chat interface {
	AnswerIn(ctx context.Context, userID int, conversation, question string) (chat.Reply, error)
	Guide(ctx context.Context, userID int, conversation string, request chat.GuideRequest) (chat.Reply, error)
}

// History は、会話の履歴の読み出しと、画面の途中の状態の保存。
type History interface {
	Conversations(ctx context.Context, userID int) ([]usage.ConversationSummary, error)
	Conversation(ctx context.Context, userID int, conversation string) ([]usage.Exchange, error)
	SaveSteps(ctx context.Context, id int64, steps []byte) error
	SaveReply(ctx context.Context, id int64, reply []byte) error
}

// Options は、受け口が使う部品。
type Options struct {
	Users     Users
	Platform  Platform
	Sales     Sales
	Forecasts Forecasts
	Chat      Chat
	History   History // 会話の履歴

	LoginsPerMinute int // 全体のログインの上限（1 分あたり）。0 なら、既定の値（docs/adr/0025-login-global-limit.md）
}

type handlers struct {
	users     Users
	platform  Platform
	sales     Sales
	forecasts Forecasts
	chat      Chat
	history   History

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
	router.Use(gin.Logger(), gin.CustomRecovery(func(c *gin.Context, _ any) { httpkit.InternalFailure(c) }))
	router.Use(h.requireToken)
	api.RegisterHandlersWithOptions(router, h, api.GinServerOptions{
		ErrorHandler: func(c *gin.Context, _ error, _ int) { httpkit.BadRequest(c) },
	})
	registerDocs(router)
	return router
}

// トークンなしで呼べる経路。ここに無いものは、全部トークンが要る
var publicPaths = map[string]bool{"/login": true, "/health": true, "/docs": true, "/openapi.json": true}

func (h *handlers) requireToken(c *gin.Context) {
	if publicPaths[c.FullPath()] {
		return
	}
	cookie, ok := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if !ok {
		httpkit.Unauthorized(c)
		return
	}
	email, err := h.platform.VerifyCookie(c.Request.Context(), cookie)
	if err != nil {
		httpkit.Unauthorized(c)
		return
	}
	userID, _, err := h.users.UserOf(c.Request.Context(), email)
	if errors.Is(err, auth.ErrUnknownUser) {
		httpkit.Unauthorized(c)
		return
	}
	if err != nil {
		httpkit.InternalError(c, err)
		return
	}
	// 役割は、要求のたびに読む。担当の変更が、すぐ効くように
	store, err := h.users.StoreOf(c.Request.Context(), userID)
	if errors.Is(err, auth.ErrUnknownUser) {
		httpkit.Unauthorized(c)
		return
	}
	if err != nil {
		httpkit.InternalError(c, err)
		return
	}
	if store != nil {
		c.Request = c.Request.WithContext(access.Limit(c.Request.Context(), *store))
	}
	httpkit.SetUserID(c, userID)
}
