package identity

import (
	"context"
	"os"
	"testing"
	"time"

	firebase "firebase.google.com/go/v4"
	fbauth "firebase.google.com/go/v4/auth"

	"storechat/internal/auth"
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
	claims := map[string]any{"email": "demo@example.com", "email_verified": true}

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

// T-526: セッション Cookie は、メールが確認済みで、知っている入り方で、ログインから 8 時間（と、Cookie を作るまでの 5 分）以内のときだけ通る。
// 同じ Identity Platform を使う別のアプリ（MixSim）は、未確認のメールでも、14 日の Cookie を作る。
func TestSessionOfChecksTheCookie(t *testing.T) {
	now := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	token := func(age time.Duration, provider string, claims map[string]any) *fbauth.Token {
		return &fbauth.Token{AuthTime: now.Add(-age).Unix(), Firebase: fbauth.FirebaseInfo{SignInProvider: provider}, Claims: claims}
	}
	verified := map[string]any{"email": "Demo@example.com", "email_verified": true}

	got, err := sessionOf(token(8*time.Hour+4*time.Minute, "google.com", verified), now)
	if err != nil || got != (auth.Identity{Email: "demo@example.com", SignIn: auth.SignInGoogle}) {
		t.Fatalf("通るはずの Cookie: %+v %v", got, err)
	}
	for name, bad := range map[string]*fbauth.Token{
		"メールが未確認":         token(time.Minute, "password", map[string]any{"email": "demo@example.com", "email_verified": false}),
		"確認済みかが分からない":     token(time.Minute, "password", map[string]any{"email": "demo@example.com"}),
		"メールがない":          token(time.Minute, "password", map[string]any{"email_verified": true}),
		"知らない入り方":         token(time.Minute, "anonymous", verified),
		"8 時間 5 分より前に入った": token(8*time.Hour+6*time.Minute, "password", verified),
	} {
		if _, err := sessionOf(bad, now); err != auth.ErrInvalidToken {
			t.Errorf("%s: %v", name, err)
		}
	}
}
