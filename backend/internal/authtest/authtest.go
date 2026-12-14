// Package authtest は、テストで Identity Platform の Auth エミュレーターを使うための道具（docs/adr/0029-identity-platform-login.md）。
package authtest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"testing"
	"time"

	firebase "firebase.google.com/go/v4"
	fbauth "firebase.google.com/go/v4/auth"

	authid "storechat/internal/auth/identity"
)

// テスト用のエミュレーター（TEST_FIREBASE_AUTH_EMULATOR_HOST）があれば、そちらを使う。手元の画面のエミュレーターに、
// テストのアカウントをためないため（ADR-0029）。CI はエミュレーターが 1 つなので、この変数はない。
// Admin SDK は FIREBASE_AUTH_EMULATOR_HOST を読むので、テストのプロセスの中で入れ替える。
func init() {
	if host := os.Getenv("TEST_FIREBASE_AUTH_EMULATOR_HOST"); host != "" {
		os.Setenv("FIREBASE_AUTH_EMULATOR_HOST", host)
	}
}

func projectID(t *testing.T) string {
	t.Helper()
	if os.Getenv("FIREBASE_AUTH_EMULATOR_HOST") == "" {
		t.Fatal("FIREBASE_AUTH_EMULATOR_HOST がありません。開発コンテナで実行してください")
	}
	id := os.Getenv("IDENTITY_PLATFORM_PROJECT_ID")
	if id == "" {
		t.Fatal("IDENTITY_PLATFORM_PROJECT_ID がありません")
	}
	return id
}

// Client は、Auth エミュレーターにつながる Admin SDK のクライアントを作る。
func Client(t *testing.T) *fbauth.Client {
	t.Helper()
	ctx := context.Background()
	app, err := firebase.NewApp(ctx, &firebase.Config{ProjectID: projectID(t)})
	if err != nil {
		t.Fatal(err)
	}
	client, err := app.Auth(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

// Platform は、Auth エミュレーターにつながる authid.Platform を作る。
func Platform(t *testing.T) *authid.Platform {
	t.Helper()
	return authid.NewPlatform(Client(t), time.Now)
}

// CreateUser は、Admin SDK でメール・パスワードのアカウントを作る（確認済みのメール。cmd/seed と同じ形）。
func CreateUser(t *testing.T, client *fbauth.Client, email, password string) {
	t.Helper()
	ctx := context.Background()
	if _, err := client.CreateUser(ctx, (&fbauth.UserToCreate{}).Email(email).Password(password).EmailVerified(true)); err != nil {
		t.Fatal(err)
	}
}

// SignInWithPassword は、エミュレーターにメール・パスワードでログインし、ID トークンを返す。
func SignInWithPassword(t *testing.T, email, password string) string {
	t.Helper()
	return restIDToken(t, "accounts:signInWithPassword", map[string]any{
		"email": email, "password": password, "returnSecureToken": true,
	})
}

// SignInWithGoogle は、エミュレーターに偽の Google ログインをさせ、ID トークンを返す（確認済みのメールとして）。
func SignInWithGoogle(t *testing.T, email string) string {
	t.Helper()
	fake, err := json.Marshal(map[string]any{
		"sub": "google-test-" + email, "email": email, "email_verified": true,
	})
	if err != nil {
		t.Fatal(err)
	}
	postBody := "id_token=" + url.QueryEscape(string(fake)) + "&providerId=google.com"
	return restIDToken(t, "accounts:signInWithIdp", map[string]any{
		"postBody": postBody, "requestUri": "http://localhost",
		"returnSecureToken": true, "returnIdpCredential": true,
	})
}

func restIDToken(t *testing.T, endpoint string, body map[string]any) string {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	endpointURL := fmt.Sprintf("http://%s/identitytoolkit.googleapis.com/v1/%s?key=any",
		os.Getenv("FIREBASE_AUTH_EMULATOR_HOST"), endpoint)
	resp, err := http.Post(endpointURL, "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var result struct {
		IDToken string `json:"idToken"`
		Error   *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if result.Error != nil {
		t.Fatalf("エミュレーターへのログインに失敗しました（%s）: %s", endpoint, result.Error.Message)
	}
	return result.IDToken
}
