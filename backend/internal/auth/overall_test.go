package auth_test

import (
	"testing"
	"time"

	authadapter "storechat/internal/auth"
)

var issuedAt = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

// T-160: ログインの試行は、メールアドレスに関係なく、全体で 1 分に 60 回まで（docs/adr/0025-login-global-limit.md）
func TestOverallAttemptsAreLimitedPerMinute(t *testing.T) {
	now := issuedAt
	attempts := authadapter.NewAttempts(func() time.Time { return now })

	for i := range 60 {
		if !attempts.AllowOverall() {
			t.Fatalf("%d 回目が断られました", i+1)
		}
	}
	if attempts.AllowOverall() {
		t.Error("61 回目が通りました")
	}

	now = now.Add(time.Minute + time.Second)
	if !attempts.AllowOverall() {
		t.Error("1 分たっても断られました")
	}
}

// T-170: 全体の上限は、あとから替えられる。替えた数で、断る（docs/adr/0025-login-global-limit.md）
func TestOverallLimitCanBeChanged(t *testing.T) {
	now := issuedAt
	attempts := authadapter.NewAttempts(func() time.Time { return now })
	attempts.SetOverallLimit(3)

	for i := range 3 {
		if !attempts.AllowOverall() {
			t.Fatalf("%d 回目が断られました", i+1)
		}
	}
	if attempts.AllowOverall() {
		t.Error("4 回目が通りました")
	}

	now = now.Add(time.Minute + time.Second)
	if !attempts.AllowOverall() {
		t.Error("1 分たっても断られました")
	}
}
