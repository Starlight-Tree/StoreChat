package auth_test

import (
	"testing"
	"time"

	"storechat/internal/auth"
)

// T-92
func TestRepeatedFailuresAreBlockedForAMinute(t *testing.T) {
	now := issuedAt
	attempts := auth.NewAttempts(func() time.Time { return now })

	for i := range 10 {
		if !attempts.Allow("a@example.com") {
			t.Fatalf("%d 回目が断られました", i+1)
		}
	}
	if attempts.Allow("a@example.com") {
		t.Error("11 回目が通りました")
	}
	if attempts.Allow("A@Example.com") {
		t.Error("大文字にすると通りました")
	}
	if !attempts.Allow("b@example.com") {
		t.Error("別のメールアドレスが断られました")
	}

	now = now.Add(time.Minute + time.Second)
	if !attempts.Allow("a@example.com") {
		t.Error("1 分たっても断られました")
	}
}

// T-92
func TestSuccessClearsTheCount(t *testing.T) {
	attempts := auth.NewAttempts(func() time.Time { return issuedAt })
	for range 9 {
		attempts.Allow("a@example.com")
	}
	attempts.Succeeded("a@example.com")
	for i := range 10 {
		if !attempts.Allow("a@example.com") {
			t.Fatalf("成功のあと %d 回目が断られました", i+1)
		}
	}
}
