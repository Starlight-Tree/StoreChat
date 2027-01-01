// StoreChat の API。設定は環境変数で受け取る。
//
//	DATABASE_URL  PostgreSQL の接続先
//	ALLOYDB_INSTANCE  つなぐ AlloyDB のインスタンス。あれば、DATABASE_URL のホストの代わりに、AlloyDB のコネクタでつなぐ（本番。docs/adr/0010-publishing.md）
//	IDENTITY_PLATFORM_PROJECT_ID  ログイン（Identity Platform）の GCP プロジェクト ID（docs/adr/0029-identity-platform-login.md）
//	FIREBASE_AUTH_EMULATOR_HOST  Auth エミュレーターの接続先（手元だけ。本番にあると、API は起動しない）
//	IDENTITY_PLATFORM_API_KEY・DOCS_DEMO_EMAIL・DOCS_DEMO_PASSWORD  /docs の試し打ちが自動でログインするための、キーと公開のデモ口座（どれかを省くと、ログインは手で行う。docs/adr/0022-api-docs-try-it.md）
//	AUTH_EMULATOR_HOST_BROWSER  ブラウザーから見た Auth エミュレーターの接続先。/docs の試し打ちで使う（手元だけ。省くと FIREBASE_AUTH_EMULATOR_HOST）
//	ANTHROPIC_API_KEY  Claude API のキー。無く、WIF の設定（ANTHROPIC_FEDERATION_RULE_ID ほか。docs/adr/0061-question-evals-on-actions.md）も無いと、チャットは 502 を返す
//	ANTHROPIC_MODEL    使うモデル（省くと docs/adr/0008-chat-model.md のもの）
//	AI_PROVIDER        質問を読み取る AI。claude（省くとこれ）か gemini。gemini は手元だけ（docs/adr/0036-gemini-local.md）
//	GEMINI_API_KEY     Gemini API のキー。AI_PROVIDER=gemini のときに要る
//	GEMINI_MODEL       使う Gemini のモデル（省くと docs/adr/0036-gemini-local.md のもの）
//	CHAT_DAILY_QUESTIONS  1 人の 1 日の質問の上限（省くと 100）
//	CHAT_DAILY_YEN        全員の 1 日の AI の費用の上限・円（省くと 300）
//	LOGIN_OVERALL_PER_MINUTE  全体のログインの上限・1 分あたり（省くと 60。docs/adr/0025-login-global-limit.md）
//	GUIDE_DAILY_ANSWERS   1 人の 1 日のガイドの答えの上限（省くと 200。docs/adr/0028-guide-daily-limit.md）
//	GUIDE_DAILY_ANSWERS_OVERALL  全員の合計の 1 日のガイドの答えの上限（省くと 1000。docs/adr/0030-open-google-login.md）
//	DATA_AGENT         用意した集計で答えられない質問を調べる、BigQuery の会話型分析のエージェントの名前（projects/…/locations/…/dataAgents/…。省くと調べない。docs/adr/0072-bigquery-fallback.md）
//	DATA_AGENT_SERVICE_ACCOUNT  調べる AI を呼ぶ、専用のサービスアカウントのメールアドレス（省くと、API 自身の権限で呼ぶ）
//	DATA_AGENT_BASE_URL  調べる AI の偽物の接続先（E2E 用。認証を付けない。本番では使えない）
//	EXPLORE_DAILY_ANSWERS  全員の合計の 1 日の調べる回数の上限（省くと 30）
//	EXPLORATION_REVIEWERS  調べた質問を採用できる人のメールアドレス（コンマで区切る。省くと、だれも使えない。docs/adr/0075-adopted-queries.md）
//	PORT               待ち受けるポート（省くと 8080）
//	GOOGLE_CLOUD_PROJECT  ログに追跡の番号を付ける GCP プロジェクト（省くと付けない。docs/adr/0034-modern-practices.md）
//	OTEL_EXPORTER_OTLP_TRACES_ENDPOINT  トレースの送り先（省くと送らない。手元で MLflow に送るときだけ。docs/adr/0054-mlflow-evals.md）
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"storechat/internal/access"
	analyticshttp "storechat/internal/analytics/http"
	analyticspg "storechat/internal/analytics/postgres"
	authhttp "storechat/internal/auth/http"
	authpg "storechat/internal/auth/postgres"
	"storechat/internal/chat"
	chathttp "storechat/internal/chat/http"
	chatpdf "storechat/internal/chat/pdf"
	"storechat/internal/db"
	forecasthttp "storechat/internal/forecast/http"
	forecastpg "storechat/internal/forecast/postgres"
	homehttp "storechat/internal/home/http"
	homepg "storechat/internal/home/postgres"
	httpapi "storechat/internal/http"
	"storechat/internal/logging"
	preferencehttp "storechat/internal/preference/http"
	preferencepg "storechat/internal/preference/postgres"
	"storechat/internal/telemetry"
	usagehttp "storechat/internal/usage/http"
	usagepg "storechat/internal/usage/postgres"
)

func main() {
	logging.Setup()
	if err := run(); err != nil {
		logging.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// トレースの送り先は、環境変数にあるときだけ（本番は無い。docs/adr/0054-mlflow-evals.md）。失敗しても、アプリは止めない
	flush, err := telemetry.Setup(ctx)
	if err != nil {
		slog.Error("トレースを送れません。送らずに続けます", "error", err)
	}
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := flush(flushCtx); err != nil {
			slog.Error("たまっているトレースを送れませんでした", "error", err)
		}
	}()

	platform, err := newPlatform(ctx)
	if err != nil {
		return err
	}
	limits, err := readLimits()
	if err != nil {
		return err
	}
	loginsPerMinute, err := readLoginOverallLimit()
	if err != nil {
		return err
	}
	guideOverall, err := readGuideOverallLimit()
	if err != nil {
		return err
	}
	guidePerDay, err := readGuideLimit()
	if err != nil {
		return err
	}
	ai, err := newAI(ctx)
	if err != nil {
		return err
	}
	explorer, err := newExplorer(ctx)
	if err != nil {
		return err
	}
	explorePerDay, err := readExploreLimit()
	if err != nil {
		return err
	}
	reviewers, err := access.ParseReviewers(os.Getenv("EXPLORATION_REVIEWERS"))
	if err != nil {
		return fmt.Errorf("EXPLORATION_REVIEWERS: %w", err)
	}
	pool, err := db.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()

	users := authpg.NewUsers(pool)
	sales := analyticspg.NewSales(pool)
	forecasts := forecastpg.NewReader(pool)
	ledger := usagepg.NewLedger(pool, limits, time.Now).WithGuideLimit(guidePerDay).WithGuideOverallLimit(guideOverall).WithExploreLimit(explorePerDay) // 上限と、質問と会話の記録

	preferences := preferencepg.New(pool) // 覚えている設定（docs/adr/0077-remembered-answers.md）

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	chatService := chat.NewService(chat.Options{
		AI:          ai,
		Sales:       sales,
		Forecasts:   forecasts,
		Usage:       ledger,
		Memory:      ledger,
		Preferences: preferences,
		Printer:     chatpdf.Printer{}, // A3 のレポートの PDF（docs/adr/0059-a3-report.md）

		Explorer:     explorer,
		Explorations: ledger,
		Adoptions:    ledger,
		Verified:     chat.VerifiedQuestions(), // AI を通さずに答える、確かめ済みの質問（docs/adr/0084-verified-questions.md）
	})
	httpServer := &http.Server{
		Addr: ":" + port,
		Handler: httpapi.New(httpapi.Options{
			Auth:       authhttp.New(users, platform, loginsPerMinute, reviewers),
			Users:      users,
			Platform:   platform,
			Reviewers:  reviewers,
			Analytics:  analyticshttp.New(sales),
			Forecast:   forecasthttp.New(forecasts),
			Chat:       chathttp.New(chatService, ledger, sales, ledger),
			Usage:      usagehttp.New(ledger),
			Home:       homehttp.New(homepg.NewMetrics(pool)), // 最初の画面の追っている指標（docs/adr/0068-home-briefing.md）
			Preference: preferencehttp.New(preferences),
			ProjectID:  os.Getenv("GOOGLE_CLOUD_PROJECT"),
			DocsLogin:  docsLogin(),
		}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelError),
	}

	failed := make(chan error, 1)
	go func() { failed <- httpServer.ListenAndServe() }()
	slog.Info("待ち受けを始めました", "port", port)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
