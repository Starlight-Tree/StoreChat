// Package http は、API の入口。全機能を組み立てる唯一の場所（docs/adr/0032-feature-modules.md）。
// 型と経路は openapi.yaml から作ったもの（http/api）。各機能のルートだけを使い、子フォルダ（postgres など）は使わない。
package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"storechat/internal/access"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"

	"storechat/internal/auth"
)

// 受け口が使う部品。使う側のここで、必要な操作だけを宣言する（実装は auth・analytics などにある）。
// 受け口は、実装の型を知らない。差し替えるときは、Options に渡すものを替えるだけ。

// AuthAPI は、ログインの入口（auth/http）。
type AuthAPI interface {
	Login(ctx context.Context, request api.LoginRequestObject) (api.LoginResponseObject, error)
	UpdateDisplayName(ctx context.Context, request api.UpdateDisplayNameRequestObject) (api.UpdateDisplayNameResponseObject, error)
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
	GetSales(ctx context.Context, request api.GetSalesRequestObject) (api.GetSalesResponseObject, error)
	GetSalesRanking(ctx context.Context, request api.GetSalesRankingRequestObject) (api.GetSalesRankingResponseObject, error)
	GetInventory(ctx context.Context, request api.GetInventoryRequestObject) (api.GetInventoryResponseObject, error)
	GetStockouts(ctx context.Context, request api.GetStockoutsRequestObject) (api.GetStockoutsResponseObject, error)
	GetSpend(ctx context.Context, request api.GetSpendRequestObject) (api.GetSpendResponseObject, error)
	GetRepeat(ctx context.Context, request api.GetRepeatRequestObject) (api.GetRepeatResponseObject, error)
	GetMonthlyReport(ctx context.Context, request api.GetMonthlyReportRequestObject) (api.GetMonthlyReportResponseObject, error)
	GetMonthlyReportExcel(ctx context.Context, request api.GetMonthlyReportExcelRequestObject) (api.GetMonthlyReportExcelResponseObject, error)
}

// ChatAPI は、質問・ガイド・会話の履歴の入口（chat/http）。
type ChatAPI interface {
	PostChat(ctx context.Context, request api.PostChatRequestObject) (api.PostChatResponseObject, error)
	PostGuide(ctx context.Context, request api.PostGuideRequestObject) (api.PostGuideResponseObject, error)
	GetCatalog(ctx context.Context, request api.GetCatalogRequestObject) (api.GetCatalogResponseObject, error)
	ListConversations(ctx context.Context, request api.ListConversationsRequestObject) (api.ListConversationsResponseObject, error)
	GetConversation(ctx context.Context, request api.GetConversationRequestObject) (api.GetConversationResponseObject, error)
	DeleteConversation(ctx context.Context, request api.DeleteConversationRequestObject) (api.DeleteConversationResponseObject, error)
}

// ForecastAPI は、予測の入口（forecast/http）。
type ForecastAPI interface {
	GetForecast(ctx context.Context, request api.GetForecastRequestObject) (api.GetForecastResponseObject, error)
	GetForecastAccuracy(ctx context.Context, request api.GetForecastAccuracyRequestObject) (api.GetForecastAccuracyResponseObject, error)
}

// Options は、受け口が使う部品。
type Options struct {
	Auth      AuthAPI
	Analytics AnalyticsAPI
	Forecast  ForecastAPI
	Chat      ChatAPI
	Users     Users
	Platform  Platform
	ProjectID string     // ログの追跡の番号に使う GCP プロジェクト。空なら、番号を付けない
	DocsLogin *DocsLogin // /docs の試し打ちが、自動でログインする設定。nil なら、手で行う
}

type handlers struct {
	AuthAPI      // ログインの入口
	AnalyticsAPI // 集計の入口
	ForecastAPI  // 予測の入口
	ChatAPI      // 質問・ガイド・会話の履歴の入口

	users    Users
	platform Platform
}

var _ api.StrictServerInterface = (*handlers)(nil)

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
	// 型付きの入口に渡る context（Gin の要求）からも、要求の context の値（担当の店舗の制限など）が読めるようにする
	router.ContextWithFallback = true
	router.Use(logRequests(options.ProjectID), recoverPanics(), limitBody)
	router.Use(h.requireToken)
	strict := api.NewStrictHandlerWithOptions(h, nil, api.StrictGinServerOptions{
		RequestErrorHandlerFunc:  func(c *gin.Context, _ error) { httpkit.BadRequest(c) }, // 本文が読めない
		HandlerErrorFunc:         httpkit.InternalError,                                   // 入口が返した、想定外の失敗
		ResponseErrorHandlerFunc: replyFailed,
	})
	api.RegisterHandlersWithOptions(router, strict, api.GinServerOptions{
		ErrorHandler: func(c *gin.Context, _ error, _ int) { httpkit.BadRequest(c) }, // 経路・指定の誤り
	})
	registerDocs(router, options.DocsLogin)
	return router
}

// replyFailed は、返事を書けなかったときの扱い。書き始めたあと（相手が接続を切った）なら、サーバーの失敗にしない。
func replyFailed(c *gin.Context, err error) {
	if c.Writer.Written() {
		slog.WarnContext(c.Request.Context(), "返事を書けません", "error", err)
		return
	}
	httpkit.InternalError(c, err)
}

const maxBodyBytes = 16 << 10

// limitBody は、本文を 16 KiB までにする。超えた本文は読めないので、400 になる。
func limitBody(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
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
