package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	firebase "firebase.google.com/go/v4"
	"google.golang.org/api/option"

	authid "storechat/internal/auth/identity"
	"storechat/internal/chat"
	"storechat/internal/chat/claude"
	"storechat/internal/chat/dataagent"
	"storechat/internal/chat/gemini"
	httpapi "storechat/internal/http"
	"storechat/internal/usage"
)

// 環境変数を読む関数と、それで部品を作る関数。環境変数の一覧は main.go の先頭。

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

// newPlatform は、ログインを確かめる Identity Platform の道具を作る（docs/adr/0029-identity-platform-login.md）。
// Cloud Run（K_SERVICE がある）で、Auth エミュレーターの設定（FIREBASE_AUTH_EMULATOR_HOST）があるときは、起動しない。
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
