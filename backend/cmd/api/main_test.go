package main

import (
	"context"
	"fmt"
	"testing"
)

// T-170: 全体のログインの上限は、LOGIN_OVERALL_PER_MINUTE で替えられる。省くと 0（API は、既定の 60 を使う）。
// 1 未満の値と整数でない値は、起動時に断る（docs/adr/0025-login-global-limit.md）
func TestReadLoginOverallLimit(t *testing.T) {
	cases := []struct {
		name    string
		value   string
		want    int
		wantErr bool
	}{
		{"省いたとき", "", 0, false},
		{"整数", "1000", 1000, false},
		{"1", "1", 1, false},
		{"0", "0", 0, true},
		{"負の数", "-5", 0, true},
		{"整数でない", "many", 0, true},
		{"小数", "1.5", 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("LOGIN_OVERALL_PER_MINUTE", c.value)
			got, err := readLoginOverallLimit()
			if (err != nil) != c.wantErr || got != c.want {
				t.Errorf("got %d, err=%v。期待は %d、エラー=%v", got, err, c.want, c.wantErr)
			}
		})
	}
}

// T-186: Cloud Run で、Auth エミュレーターの設定（FIREBASE_AUTH_EMULATOR_HOST）があると、起動しない
func TestNewPlatformRefusesEmulatorOnCloudRun(t *testing.T) {
	t.Setenv("K_SERVICE", "storechat-api")
	t.Setenv("FIREBASE_AUTH_EMULATOR_HOST", "127.0.0.1:9099")
	t.Setenv("IDENTITY_PLATFORM_PROJECT_ID", "storechat-test")

	if _, err := newPlatform(context.Background()); err == nil {
		t.Fatal("断りませんでした")
	}
}

func TestNewPlatformRequiresProjectID(t *testing.T) {
	t.Setenv("K_SERVICE", "")
	t.Setenv("FIREBASE_AUTH_EMULATOR_HOST", "")
	t.Setenv("IDENTITY_PLATFORM_PROJECT_ID", "")

	if _, err := newPlatform(context.Background()); err == nil {
		t.Fatal("断りませんでした")
	}
}

// T-210: 手元の AI は、指定があるときだけ Gemini にする。本番と、キーが無いときは、起動を失敗させる（docs/adr/0036-gemini-local.md）
func TestNewAI(t *testing.T) {
	cases := []struct {
		name    string
		env     map[string]string
		want    string
		wantErr bool
	}{
		{"指定が無い", nil, "*claude.Client", false},
		{"claude", map[string]string{"AI_PROVIDER": "claude"}, "*claude.Client", false},
		{"gemini とキー", map[string]string{"AI_PROVIDER": "gemini", "GEMINI_API_KEY": "test-dummy-key"}, "*gemini.Client", false},
		{"gemini でキーが無い", map[string]string{"AI_PROVIDER": "gemini"}, "", true},
		{"本番で gemini", map[string]string{"AI_PROVIDER": "gemini", "GEMINI_API_KEY": "test-dummy-key", "K_SERVICE": "storechat-api"}, "", true},
		{"知らない指定", map[string]string{"AI_PROVIDER": "other"}, "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, name := range []string{"AI_PROVIDER", "GEMINI_API_KEY", "GEMINI_MODEL", "K_SERVICE", "ANTHROPIC_MODEL"} {
				t.Setenv(name, c.env[name])
			}
			ai, err := newAI(context.Background())
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v。エラーの期待は %v", err, c.wantErr)
			}
			if !c.wantErr && fmt.Sprintf("%T", ai) != c.want {
				t.Errorf("AI = %T。期待は %s", ai, c.want)
			}
		})
	}
}

// T-449: Claude に入る設定は、API キーか WIF（ANTHROPIC_FEDERATION_RULE_ID）のどちらかがあればよい。
// どちらも無いときだけ、起動時に警告する（docs/adr/0061-question-evals-on-actions.md）
func TestClaudeCredentialSet(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want bool
	}{
		{"どちらも無い", nil, false},
		{"API キー", map[string]string{"ANTHROPIC_API_KEY": "test-dummy-key"}, true},
		{"WIF", map[string]string{"ANTHROPIC_FEDERATION_RULE_ID": "test-dummy-rule"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, name := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_FEDERATION_RULE_ID"} {
				t.Setenv(name, c.env[name])
			}
			if got := claudeCredentialSet(); got != c.want {
				t.Errorf("claudeCredentialSet() = %v。期待は %v", got, c.want)
			}
		})
	}
}

// T-570: 調べる AI は、DATA_AGENT があるときだけ使う。偽物の接続先（DATA_AGENT_BASE_URL）は、Cloud Run では断る（docs/adr/0072-bigquery-fallback.md）
func TestNewExplorer(t *testing.T) {
	const agent = "projects/test-project/locations/asia-northeast1/dataAgents/storechat"
	cases := []struct {
		name    string
		env     map[string]string
		want    bool
		wantErr bool
	}{
		{"指定が無い", nil, false, false},
		{"偽物に向ける", map[string]string{"DATA_AGENT": agent, "DATA_AGENT_BASE_URL": "http://localhost:1"}, true, false},
		{"名前の形が違う", map[string]string{"DATA_AGENT": "storechat", "DATA_AGENT_BASE_URL": "http://localhost:1"}, false, true},
		{"本番で偽物に向ける", map[string]string{"DATA_AGENT": agent, "DATA_AGENT_BASE_URL": "http://localhost:1", "K_SERVICE": "storechat-api"}, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, name := range []string{"DATA_AGENT", "DATA_AGENT_BASE_URL", "K_SERVICE"} {
				t.Setenv(name, c.env[name])
			}
			explorer, err := newExplorer(context.Background())
			if (err != nil) != c.wantErr || (explorer != nil) != c.want {
				t.Errorf("得た: %v %v。使う期待は %v、エラーの期待は %v", explorer, err, c.want, c.wantErr)
			}
		})
	}
}

// T-744: 1 人の 1 日の質問の上限は、CHAT_DAILY_QUESTIONS で替えられる。省くと 100
func TestReadQuestionLimit(t *testing.T) {
	for value, want := range map[string]int{"": 100, "0": 0, "1000": 1000} {
		t.Setenv("CHAT_DAILY_QUESTIONS", value)
		if got, err := readLimits(); err != nil || got.QuestionsPerDay != want {
			t.Errorf("%q: %d %v。期待は %d", value, got.QuestionsPerDay, err, want)
		}
	}
}

// T-574: 調べる回数の上限は、EXPLORE_DAILY_ANSWERS で替えられる。省くと 30
func TestReadExploreLimit(t *testing.T) {
	for value, want := range map[string]int{"": 30, "0": 0, "100": 100} {
		t.Setenv("EXPLORE_DAILY_ANSWERS", value)
		if got, err := readExploreLimit(); err != nil || got != want {
			t.Errorf("%q: %d %v。期待は %d", value, got, err, want)
		}
	}
	for _, value := range []string{"-1", "many"} {
		t.Setenv("EXPLORE_DAILY_ANSWERS", value)
		if _, err := readExploreLimit(); err == nil {
			t.Errorf("%q は断るはず", value)
		}
	}
}
