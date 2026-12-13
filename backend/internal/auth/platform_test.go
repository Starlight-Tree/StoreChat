package auth

import (
	"context"
	"os"
	"testing"
	"time"

	firebase "firebase.google.com/go/v4"
	fbauth "firebase.google.com/go/v4/auth"

	"storechat/internal/domain/auth"
)

// T-181: 署名が違う・発行元が違う・期限切れの ID トークンは、401（ErrInvalidCredentials）が返る。
// 理由は区別しないので、どれも VerifyIDToken が断る形（通らない文字列）で確かめる。
func TestVerifyRejectsInvalidToken(t *testing.T) {
	if os.Getenv("FIREBASE_AUTH_EMULATOR_HOST") == "" {
		t.Fatal("FIREBASE_AUTH_EMULATOR_HOST がありません。開発コンテナで実行してください")
	}
	projectID := os.Getenv("IDENTITY_PLATFORM_PROJECT_ID")
	if projectID == "" {
		t.Fatal("IDENTITY_PLATFORM_PROJECT_ID がありません")
	}
	client := newEmulatorClient(t, projectID)
	platform := NewPlatform(client, time.Now)

	if _, err := platform.Verify(context.Background(), "これは ID トークンではない"); err != auth.ErrInvalidCredentials {
		t.Fatalf("得た: %v", err)
	}
}

// T-182: 5 分より前にログインした ID トークンでは、401（ErrInvalidCredentials）が返る。
// VerifyIDToken が通った後の決まりなので、decide を直に確かめる（エミュレーター不要）。
func TestDecideRejectsStaleLogin(t *testing.T) {
	now := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	claims := map[string]interface{}{"email": "demo@example.com", "email_verified": true}

	fresh := &fbauth.Token{AuthTime: now.Add(-4 * time.Minute).Unix(), Firebase: fbauth.FirebaseInfo{SignInProvider: "password"}, Claims: claims}
	if _, err := decide(fresh, now); err != nil {
		t.Fatalf("5 分以内なのに断られた: %v", err)
	}

	stale := &fbauth.Token{AuthTime: now.Add(-6 * time.Minute).Unix(), Firebase: fbauth.FirebaseInfo{SignInProvider: "password"}, Claims: claims}
	if _, err := decide(stale, now); err != auth.ErrInvalidCredentials {
		t.Fatalf("得た: %v", err)
	}
}

func newEmulatorClient(t *testing.T, projectID string) *fbauth.Client {
	t.Helper()
	ctx := context.Background()
	app, err := firebase.NewApp(ctx, &firebase.Config{ProjectID: projectID})
	if err != nil {
		t.Fatal(err)
	}
	client, err := app.Auth(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return client
}
