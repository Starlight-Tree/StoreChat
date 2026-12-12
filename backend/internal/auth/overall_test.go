package auth_test

import (
	"testing"
	"time"

	"storechat/internal/auth"
)

// T-160: ログインの試行は、メールアドレスに関係なく、全体で 1 分に 60 回まで（docs/adr/0025-login-global-limit.md）
func TestOverallAttemptsAreLimitedPerMinute(t *testing.T) {
	now := issuedAt
	attempts := auth.NewAttempts(func() time.Time { return now })

	for i := range 60 {
		if !attempts.AllowOverall() {
			t.Fatalf("%d 回目が断られました", i+1)
		}
		// 成功しても、全体の数は減らない
		attempts.Succeeded("a@example.com")
	}
	if attempts.AllowOverall() {
		t.Error("61 回目が通りました")
	}

	now = now.Add(time.Minute + time.Second)
	if !attempts.AllowOverall() {
		t.Error("1 分たっても断られました")
	}
}

// T-161: 全体の上限と、メールアドレスごとの上限は、別に数える
func TestOverallAndPerAddressLimitsAreSeparate(t *testing.T) {
	attempts := auth.NewAttempts(func() time.Time { return issuedAt })
	for range 60 {
		attempts.AllowOverall()
	}
	if !attempts.Allow("a@example.com") {
		t.Error("全体の数で、メールアドレスごとの試行が断られました")
	}

	fresh := auth.NewAttempts(func() time.Time { return issuedAt })
	for range 10 {
		fresh.Allow("b@example.com")
	}
	if !fresh.AllowOverall() {
		t.Error("メールアドレスごとの失敗が、全体の数に入っています")
	}
	if fresh.Allow("b@example.com") {
		t.Error("全体に余裕があっても、メールアドレスごとの 11 回目は断るはずです")
	}
}

// T-170: 全体の上限は、あとから替えられる。替えた数で、断る（docs/adr/0025-login-global-limit.md）
func TestOverallLimitCanBeChanged(t *testing.T) {
	now := issuedAt
	attempts := auth.NewAttempts(func() time.Time { return now })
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
