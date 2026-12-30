// Package http は、API の入口。全機能を組み立てる唯一の場所（docs/adr/0032-feature-modules.md）。
// 型と経路は openapi.yaml から作ったもの（http/api）。各機能のルートだけを使い、子フォルダ（postgres など）は使わない。
package http

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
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
	VerifyCookie(ctx context.Context, cookie string) (auth.Identity, error)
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
	GetInventoryOutlook(ctx context.Context, request api.GetInventoryOutlookRequestObject) (api.GetInventoryOutlookResponseObject, error)
	GetInventoryReorderPoints(ctx context.Context, request api.GetInventoryReorderPointsRequestObject) (api.GetInventoryReorderPointsResponseObject, error)
	GetInventoryEventDeadlines(ctx context.Context, request api.GetInventoryEventDeadlinesRequestObject) (api.GetInventoryEventDeadlinesResponseObject, error)
	GetInventoryStockTrend(ctx context.Context, request api.GetInventoryStockTrendRequestObject) (api.GetInventoryStockTrendResponseObject, error)
	GetInventoryStoreTrends(ctx context.Context, request api.GetInventoryStoreTrendsRequestObject) (api.GetInventoryStoreTrendsResponseObject, error)
}

// ChatAPI は、質問・ガイド・会話の履歴・A3 のレポートの入口（chat/http）。
type ChatAPI interface {
	PostChat(ctx context.Context, request api.PostChatRequestObject) (api.PostChatResponseObject, error)
	PostChatExplore(ctx context.Context, request api.PostChatExploreRequestObject) (api.PostChatExploreResponseObject, error)
	ListExplorations(ctx context.Context, request api.ListExplorationsRequestObject) (api.ListExplorationsResponseObject, error)
	ReviewExploration(ctx context.Context, request api.ReviewExplorationRequestObject) (api.ReviewExplorationResponseObject, error)
	PostGuide(ctx context.Context, request api.PostGuideRequestObject) (api.PostGuideResponseObject, error)
	GetCatalog(ctx context.Context, request api.GetCatalogRequestObject) (api.GetCatalogResponseObject, error)
	ListConversations(ctx context.Context, request api.ListConversationsRequestObject) (api.ListConversationsResponseObject, error)
	GetConversation(ctx context.Context, request api.GetConversationRequestObject) (api.GetConversationResponseObject, error)
	DeleteConversation(ctx context.Context, request api.DeleteConversationRequestObject) (api.DeleteConversationResponseObject, error)
	PostReportA3(ctx context.Context, request api.PostReportA3RequestObject) (api.PostReportA3ResponseObject, error)
}

// ForecastAPI は、予測の入口（forecast/http）。
type ForecastAPI interface {
	GetForecast(ctx context.Context, request api.GetForecastRequestObject) (api.GetForecastResponseObject, error)
	GetForecastAccuracy(ctx context.Context, request api.GetForecastAccuracyRequestObject) (api.GetForecastAccuracyResponseObject, error)
}

// UsageAPI は、利用の合計の入口（usage/http）。
type UsageAPI interface {
	GetUsageDaily(ctx context.Context, request api.GetUsageDailyRequestObject) (api.GetUsageDailyResponseObject, error)
}

// HomeAPI は、最初の画面の入口（home/http）。
type HomeAPI interface {
	GetHomeMetrics(ctx context.Context, request api.GetHomeMetricsRequestObject) (api.GetHomeMetricsResponseObject, error)
	UpdateHomeMetrics(ctx context.Context, request api.UpdateHomeMetricsRequestObject) (api.UpdateHomeMetricsResponseObject, error)
}

// PreferenceAPI は、覚えている設定の入口（preference/http）。
type PreferenceAPI interface {
	GetPreferences(ctx context.Context, request api.GetPreferencesRequestObject) (api.GetPreferencesResponseObject, error)
	DeletePreference(ctx context.Context, request api.DeletePreferenceRequestObject) (api.DeletePreferenceResponseObject, error)
	DeletePreferences(ctx context.Context, request api.DeletePreferencesRequestObject) (api.DeletePreferencesResponseObject, error)
	UpdateDefaultComparison(ctx context.Context, request api.UpdateDefaultComparisonRequestObject) (api.UpdateDefaultComparisonResponseObject, error)
}

// Options は、受け口が使う部品。
type Options struct {
	Auth       AuthAPI
	Analytics  AnalyticsAPI
	Forecast   ForecastAPI
	Chat       ChatAPI
	Usage      UsageAPI
	Home       HomeAPI
	Preference PreferenceAPI
	Users      Users
	Platform   Platform
	Reviewers  access.Reviewers // 調べた質問を採用できる人（docs/adr/0075-adopted-queries.md）
	ProjectID  string           // ログの追跡の番号に使う GCP プロジェクト。空なら、番号を付けない
	DocsLogin  *DocsLogin       // /docs の試し打ちが、自動でログインする設定。nil なら、手で行う
}

type handlers struct {
	AuthAPI       // ログインの入口
	AnalyticsAPI  // 集計の入口
	ForecastAPI   // 予測の入口
	ChatAPI       // 質問・ガイド・会話の履歴の入口
	UsageAPI      // 利用の合計の入口
	HomeAPI       // 最初の画面の入口
	PreferenceAPI // 覚えている設定の入口

	users     Users
	platform  Platform
	reviewers access.Reviewers
	roles     Roles // 使える役割を、API 仕様に書いた操作。載っていない操作は、ログインしていればだれでも
}

var _ api.StrictServerInterface = (*handlers)(nil)

// New は、API の http.Handler を作る。
func New(options Options) http.Handler {
	// 役割ごとの操作は、API 仕様に書いてある（docs/adr/0051-role-pages.md）。読めない・知らない役割があれば、起動を止める
	swagger, err := api.GetSwagger()
	if err != nil {
		panic(err)
	}
	roles, err := RolesOf(swagger)
	if err != nil {
		panic(err)
	}
	h := &handlers{AuthAPI: options.Auth, AnalyticsAPI: options.Analytics, ForecastAPI: options.Forecast,
		ChatAPI: options.Chat, UsageAPI: options.Usage, HomeAPI: options.Home, PreferenceAPI: options.Preference, users: options.Users, platform: options.Platform, reviewers: options.Reviewers, roles: roles}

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
	identity, err := h.platform.VerifyCookie(c.Request.Context(), cookie)
	if err != nil {
		httpkit.Unauthorized(c)
		return
	}
	userID, signIn, err := h.users.UserOf(c.Request.Context(), identity.Email)
	if errors.Is(err, auth.ErrUnknownUser) {
		httpkit.Unauthorized(c)
		return
	}
	if err != nil {
		httpkit.InternalError(c, err)
		return
	}
	// 入り方が記録と違う Cookie（同じログイン基盤の、別のアプリで作ったもの）は、ログインと同じく断る
	if signIn != identity.SignIn {
		httpkit.Unauthorized(c)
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
	role := access.RoleHQ
	if store != nil {
		role = access.RoleManager
		c.Request = c.Request.WithContext(access.Limit(c.Request.Context(), *store))
	} else if h.reviewers.Has(identity.Email) { // 採用できるのは、本部の人だけ
		c.Request = c.Request.WithContext(access.AllowReview(c.Request.Context()))
	}
	// 使える役割が仕様に書いてある操作は、ほかの役割を、入口に渡さずに断る。今ある役割の制限は、本部だけ
	if allowed, restricted := h.roles[c.Request.Method+" "+c.FullPath()]; restricted && !slices.Contains(allowed, role) {
		httpkit.Forbidden(c, "この機能は、本部だけが使えます。")
		return
	}
	httpkit.SetUserID(c, userID)
}
