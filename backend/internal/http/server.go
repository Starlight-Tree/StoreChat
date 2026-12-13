// Package http は、API の入口。全機能を組み立てる唯一の場所（docs/adr/0032-feature-modules.md）。
// 型と経路は openapi.yaml から作ったもの（http/api）。各機能のルートだけを使い、子フォルダ（postgres など）は使わない。
package http

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	openapi_types "github.com/oapi-codegen/runtime/types"

	"storechat/internal/access"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"

	"storechat/internal/auth"
)

// 受け口が使う部品。使う側のここで、必要な操作だけを宣言する（実装は auth・analytics などにある）。
// 受け口は、実装の型を知らない。差し替えるときは、Options に渡すものを替えるだけ。

// AuthAPI は、ログインの入口（auth/http）。
type AuthAPI interface {
	Login(c *gin.Context)
}

// Users は、トークンの確認に使う、ログインした人と、担当の店舗。
type Users interface {
	UserOf(ctx context.Context, email string) (userID int, signIn string, err error)
	StoreOf(ctx context.Context, userID int) (*access.Store, error)
}

// Platform は、セッション Cookie の確認。
type Platform interface {
	VerifyCookie(ctx context.Context, cookie string) (string, error)
}

// AnalyticsAPI は、集計の入口（analytics/http）。
type AnalyticsAPI interface {
	GetSales(c *gin.Context, params api.GetSalesParams)
	GetSalesRanking(c *gin.Context, params api.GetSalesRankingParams)
	GetInventory(c *gin.Context, params api.GetInventoryParams)
	GetStockouts(c *gin.Context, params api.GetStockoutsParams)
	GetSpend(c *gin.Context, params api.GetSpendParams)
	GetRepeat(c *gin.Context, params api.GetRepeatParams)
}

// ChatAPI は、質問・ガイド・会話の履歴の入口（chat/http）。
type ChatAPI interface {
	PostChat(c *gin.Context)
	PostGuide(c *gin.Context)
	GetCatalog(c *gin.Context)
	ListConversations(c *gin.Context)
	GetConversation(c *gin.Context, conversationId openapi_types.UUID)
}

// ForecastAPI は、予測の入口（forecast/http）。
type ForecastAPI interface {
	GetForecast(c *gin.Context, params api.GetForecastParams)
	GetForecastAccuracy(c *gin.Context)
}

// Options は、受け口が使う部品。
type Options struct {
	Auth      AuthAPI
	Analytics AnalyticsAPI
	Forecast  ForecastAPI
	Chat      ChatAPI
	Users     Users
	Platform  Platform
	ProjectID string // ログの追跡の番号に使う GCP プロジェクト。空なら、番号を付けない
}

type handlers struct {
	AuthAPI      // ログインの入口
	AnalyticsAPI // 集計の入口
	ForecastAPI  // 予測の入口
	ChatAPI      // 質問・ガイド・会話の履歴の入口

	users    Users
	platform Platform
}

var _ api.ServerInterface = (*handlers)(nil)

// New は、API の http.Handler を作る。
func New(options Options) http.Handler {
	h := &handlers{AuthAPI: options.Auth, AnalyticsAPI: options.Analytics, ForecastAPI: options.Forecast,
		ChatAPI: options.Chat, users: options.Users, platform: options.Platform}

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	// X-Forwarded-For は利用者が書き換えられるので、信用しない
	if err := router.SetTrustedProxies(nil); err != nil {
		panic(err)
	}
	router.Use(logRequests(options.ProjectID), recoverPanics())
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
