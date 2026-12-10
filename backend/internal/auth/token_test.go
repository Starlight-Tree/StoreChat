package auth_test

import (
	"bytes"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"storechat/internal/auth"
)

var key = bytes.Repeat([]byte("k"), 32)

var issuedAt = time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)

func newTokens(t *testing.T, now *time.Time) *auth.Tokens {
	t.Helper()
	tokens, err := auth.NewTokens(key, func() time.Time { return *now })
	if err != nil {
		t.Fatal(err)
	}
	return tokens
}

// T-11
func TestIssuedTokenVerifies(t *testing.T) {
	now := issuedAt
	tokens := newTokens(t, &now)

	token, expiresAt, err := tokens.Issue(42)
	if err != nil {
		t.Fatal(err)
	}
	if want := issuedAt.Add(8 * time.Hour); !expiresAt.Equal(want) {
		t.Errorf("期限: %s。%s のはず", expiresAt, want)
	}
	userID, err := tokens.Verify(token)
	if err != nil {
		t.Fatal(err)
	}
	if userID != 42 {
		t.Errorf("ユーザー: %d", userID)
	}
}

// T-12
func TestTokenExpires(t *testing.T) {
	now := issuedAt
	tokens := newTokens(t, &now)
	token, expiresAt, err := tokens.Issue(1)
	if err != nil {
		t.Fatal(err)
	}

	now = expiresAt.Add(-time.Second)
	if _, err := tokens.Verify(token); err != nil {
		t.Errorf("期限の直前なのに通りません: %v", err)
	}
	now = expiresAt.Add(time.Second)
	if _, err := tokens.Verify(token); err == nil {
		t.Error("期限を過ぎたトークンが通りました")
	}
}

// T-13
func TestForgedTokensAreRejected(t *testing.T) {
	now := issuedAt
	tokens := newTokens(t, &now)

	sign := func(method jwt.SigningMethod, secret any, claims jwt.MapClaims) string {
		token, err := jwt.NewWithClaims(method, claims).SignedString(secret)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	valid := jwt.MapClaims{"sub": "1", "exp": issuedAt.Add(time.Hour).Unix()}

	// 同じ形で、正しい鍵なら通ることを先に確かめる（下の失敗が、形の違いのせいでないように）
	if _, err := tokens.Verify(sign(jwt.SigningMethodHS256, key, valid)); err != nil {
		t.Fatalf("正しいトークンが通りません: %v", err)
	}

	cases := map[string]string{
		"署名の鍵が違う":    sign(jwt.SigningMethodHS256, bytes.Repeat([]byte("x"), 32), valid),
		"HS384 の署名":  sign(jwt.SigningMethodHS384, key, valid),
		"HS512 の署名":  sign(jwt.SigningMethodHS512, key, valid),
		"署名なし（none）": sign(jwt.SigningMethodNone, jwt.UnsafeAllowNoneSignatureType, valid),
		"期限がない":      sign(jwt.SigningMethodHS256, key, jwt.MapClaims{"sub": "1"}),
		"ユーザーがない":    sign(jwt.SigningMethodHS256, key, jwt.MapClaims{"exp": issuedAt.Add(time.Hour).Unix()}),
		"ユーザーが数でない":  sign(jwt.SigningMethodHS256, key, jwt.MapClaims{"sub": "admin", "exp": issuedAt.Add(time.Hour).Unix()}),
		"トークンの形でない":  "not-a-token",
		"空":          "",
	}
	for name, token := range cases {
		if _, err := tokens.Verify(token); err == nil {
			t.Errorf("%s: 通りました", name)
		}
	}
}

// ADR-0007: 鍵は 32 バイト以上
func TestShortSigningKeyIsRefused(t *testing.T) {
	if _, err := auth.NewTokens(bytes.Repeat([]byte("k"), 31), time.Now); err == nil {
		t.Error("31 バイトの鍵を受け付けました")
	}
}
