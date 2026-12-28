// StoreChat の API。設定は環境変数で受け取る。
//
//	DATABASE_URL  PostgreSQL の接続先
//	IDENTITY_PLATFORM_PROJECT_ID  ログイン（Identity Platform）の GCP プロジェクト ID（docs/adr/0029-identity-platform-login.md）
//	ANTHROPIC_API_KEY  Claude API のキー。無く、WIF の設定（ANTHROPIC_FEDERATION_RULE_ID ほか。docs/adr/0061-question-evals-on-actions.md）も無いと、チャットは 502 を返す
//	ANTHROPIC_MODEL    使うモデル（省くと docs/adr/0008-chat-model.md のもの）
//	AI_PROVIDER        質問を読み取る AI。claude（省くとこれ）か gemini。gemini は手元だけ（docs/adr/0036-gemini-local.md）
//	GEMINI_API_KEY     Gemini API のキー。AI_PROVIDER=gemini のときに要る
//	GEMINI_MODEL       使う Gemini のモデル（省くと docs/adr/0036-gemini-local.md のもの）
//	CHAT_DAILY_QUESTIONS  1 人の 1 日の質問の上限（省くと 100）
//	CHAT_DAILY_YEN        全員の 1 日の AI の費用の上限・円（省くと 300）
//	LOGIN_OVERALL_PER_MINUTE  全体のログインの上限・1 分あたり（省くと 60。docs/adr/0025-login-global-limit.md）
//	GUIDE_DAILY_ANSWERS   1 人の 1 日のガイドの答えの上限（省くと 100。docs/adr/0028-guide-daily-limit.md）
//	GUIDE_DAILY_ANSWERS_OVERALL  全員の合計の 1 日のガイドの答えの上限（省くと 500。docs/adr/0030-open-google-login.md）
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
	"strconv"
	"syscall"
	"time"

	firebase "firebase.google.com/go/v4"
	"google.golang.org/api/option"

	"storechat/internal/access"
	analyticshttp "storechat/internal/analytics/http"
	analyticspg "storechat/internal/analytics/postgres"
	authhttp "storechat/internal/auth/http"
	authid "storechat/internal/auth/identity"
	authpg "storechat/internal/auth/postgres"
	"storechat/internal/chat"
	"storechat/internal/chat/claude"
	"storechat/internal/chat/dataagent"
	"storechat/internal/chat/gemini"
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
	"storechat/internal/usage"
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

// newPlatform は、ログインを確かめる Identity Platform の道具を作る（docs/adr/0029-identity-platform-login.md）。
// Cloud Run（K_SERVICE がある）で、Auth エミュレーターの設定（FIREBASE_AUTH_EMULATOR_HOST）があるときは、起動しない。
// newAI は、質問を読み取る AI を作る。既定は Claude。手元では、AI_PROVIDER=gemini で Gemini の無料枠も使える。
// 本番（Cloud Run）では Gemini を使わない（docs/adr/0036-gemini-local.md）。
func newAI(ctx context.Context) (chat.AI, error) {
	switch provider := os.Getenv("AI_PROVIDER"); provider {
	case "", "claude":
		model := os.Getenv("ANTHROPIC_MODEL")
		if model == "" {
			model = claude.DefaultModel
		}
		if !claudeCredentialSet() {
			slog.Warn("ANTHROPIC_API_KEY も WIF の設定もないので、チャットは使えません。")
		}
		return claude.New(model), nil
	case "gemini":
		if os.Getenv("K_SERVICE") != "" {
			return nil, errors.New("本番では AI_PROVIDER=gemini を使えません")
		}
		key := os.Getenv("GEMINI_API_KEY")
		if key == "" {
			return nil, errors.New("AI_PROVIDER=gemini には GEMINI_API_KEY が要ります")
		}
		model := os.Getenv("GEMINI_MODEL")
		if model == "" {
			model = gemini.DefaultModel
		}
		return gemini.New(ctx, key, model)
	default:
		return nil, fmt.Errorf("AI_PROVIDER は claude か gemini です: %q", provider)
	}
}

// newExplorer は、用意した集計で答えられない質問を調べる AI を作る（docs/adr/0072-bigquery-fallback.md）。
// DATA_AGENT がなければ nil（調べずに断る）。DATA_AGENT_BASE_URL があれば、認証を付けずに、その接続先（E2E の偽物）に聞く。
func newExplorer(ctx context.Context) (chat.Explorer, error) {
	agent := os.Getenv("DATA_AGENT")
	if agent == "" {
		return nil, nil
	}
	var options []option.ClientOption
	if url := os.Getenv("DATA_AGENT_BASE_URL"); url != "" {
		if os.Getenv("K_SERVICE") != "" {
			return nil, errors.New("本番では DATA_AGENT_BASE_URL を使えません")
		}
		options = append(options, option.WithEndpoint(url), option.WithoutAuthentication())
	} else if account := os.Getenv("DATA_AGENT_SERVICE_ACCOUNT"); account != "" {
		as, err := dataagent.As(ctx, account)
		if err != nil {
			return nil, err
		}
		options = append(options, as)
	}
	client, err := dataagent.New(ctx, agent, options...)
	if err != nil {
		return nil, err
	}
	return client, nil
}

// claudeCredentialSet は、Claude に入る設定（API キーか、WIF の ANTHROPIC_FEDERATION_RULE_ID）があるかを返す。
// WIF は GitHub Actions の質問の評価で使う（docs/adr/0061-question-evals-on-actions.md）。
func claudeCredentialSet() bool {
	return os.Getenv("ANTHROPIC_API_KEY") != "" || os.Getenv("ANTHROPIC_FEDERATION_RULE_ID") != ""
}

func newPlatform(ctx context.Context) (*authid.Platform, error) {
	if os.Getenv("K_SERVICE") != "" && os.Getenv("FIREBASE_AUTH_EMULATOR_HOST") != "" {
		return nil, fmt.Errorf("Cloud Run で、Auth エミュレーターの設定（FIREBASE_AUTH_EMULATOR_HOST）は使えません")
	}
	projectID := os.Getenv("IDENTITY_PLATFORM_PROJECT_ID")
	if projectID == "" {
		return nil, fmt.Errorf("IDENTITY_PLATFORM_PROJECT_ID がありません")
	}
	app, err := firebase.NewApp(ctx, &firebase.Config{ProjectID: projectID})
	if err != nil {
		return nil, fmt.Errorf("Identity Platform に接続できません: %w", err)
	}
	client, err := app.Auth(ctx)
	if err != nil {
		return nil, fmt.Errorf("Identity Platform に接続できません: %w", err)
	}
	return authid.NewPlatform(client, time.Now), nil
}

// intEnv は、環境変数 name から least 以上の整数を読む。省いたときは fallback。
func intEnv(name string, least, fallback int) (int, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < least {
		return 0, fmt.Errorf("%s は %d 以上の整数にしてください", name, least)
	}
	return n, nil
}

// readLimits は、利用の上限を環境変数から読む。無ければ既定の値。
func readLimits() (usage.Limits, error) {
	limits := usage.DefaultLimits()
	questions, err := intEnv("CHAT_DAILY_QUESTIONS", 0, limits.QuestionsPerDay)
	if err != nil {
		return limits, err
	}
	limits.QuestionsPerDay = questions
	if value := os.Getenv("CHAT_DAILY_YEN"); value != "" {
		n, err := strconv.ParseFloat(value, 64)
		if err != nil || !(n >= 0) {
			return limits, fmt.Errorf("CHAT_DAILY_YEN は 0 以上の数にしてください")
		}
		limits.YenPerDay = n
	}
	return limits, nil
}

// readGuideLimit は、ガイドの答えの 1 人 1 日の上限を環境変数から読む。省いたときは既定の値（docs/adr/0028-guide-daily-limit.md）。
func readGuideLimit() (int, error) {
	return intEnv("GUIDE_DAILY_ANSWERS", 0, usage.DefaultGuideAnswersPerDay)
}

// readGuideOverallLimit は、ガイドの答えの全員の合計の 1 日の上限を環境変数から読む。省いたときは既定の値（docs/adr/0030-open-google-login.md）。
func readGuideOverallLimit() (int, error) {
	return intEnv("GUIDE_DAILY_ANSWERS_OVERALL", 0, usage.DefaultGuideAnswersOverallPerDay)
}

// readExploreLimit は、調べる回数の全員の合計の 1 日の上限を環境変数から読む。省いたときは既定の値（docs/adr/0072-bigquery-fallback.md）。
func readExploreLimit() (int, error) {
	return intEnv("EXPLORE_DAILY_ANSWERS", 0, usage.DefaultExplorationsPerDay)
}

// readLoginOverallLimit は、全体のログインの上限を環境変数から読む。省いたときは 0（API が既定の値を使う）。
func readLoginOverallLimit() (int, error) {
	return intEnv("LOGIN_OVERALL_PER_MINUTE", 1, 0)
}

// docsLogin は、/docs の試し打ちが自動でログインする設定（docs/adr/0022-api-docs-try-it.md）。
// キー・メール・パスワードのどれかが空なら nil（ログインは手で行う）。メールとパスワードは、公開しているデモ口座。
// 手元の Auth エミュレーターは、ブラウザーから届く名前（画面と同じ AUTH_EMULATOR_HOST_BROWSER。省けば FIREBASE_AUTH_EMULATOR_HOST）で渡す。
func docsLogin() *httpapi.DocsLogin {
	login := &httpapi.DocsLogin{
		APIKey:   os.Getenv("IDENTITY_PLATFORM_API_KEY"),
		Email:    os.Getenv("DOCS_DEMO_EMAIL"),
		Password: os.Getenv("DOCS_DEMO_PASSWORD"),
	}
	if login.APIKey == "" || login.Email == "" || login.Password == "" {
		return nil
	}
	login.EmulatorHost = os.Getenv("AUTH_EMULATOR_HOST_BROWSER")
	if login.EmulatorHost == "" {
		login.EmulatorHost = os.Getenv("FIREBASE_AUTH_EMULATOR_HOST")
	}
	return login
}
