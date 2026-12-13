package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"storechat/internal/api"
	"storechat/internal/auth"
	"storechat/internal/authtest"
	"storechat/internal/dbtest"
)

// uniqueEmail は、Auth エミュレーターがテストの間も人を覚えているため、毎回違うメールアドレスを作る。
func uniqueEmail(t *testing.T) string {
	t.Helper()
	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	return "test-" + hex.EncodeToString(suffix) + "@example.com"
}

func loginHandlers(t *testing.T) (*handlers, *auth.Users) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	pool := dbtest.New(t)
	users := auth.NewUsers(pool)
	platform := authtest.Platform(t)
	attempts := auth.NewAttempts(time.Now)
	return &handlers{users: users, platform: platform, attempts: attempts}, users
}

func doLogin(t *testing.T, h *handlers, idToken string) (int, api.LoginResponse, api.Error) {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	body, err := json.Marshal(api.LoginRequest{IdToken: idToken})
	if err != nil {
		t.Fatal(err)
	}
	c.Request = httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(string(body)))
	h.Login(c)

	var okBody api.LoginResponse
	var errBody api.Error
	_ = json.Unmarshal(recorder.Body.Bytes(), &okBody)
	_ = json.Unmarshal(recorder.Body.Bytes(), &errBody)
	return recorder.Code, okBody, errBody
}

// T-177: Google の ID トークンでログインすると、200 とトークン・メールアドレスが返る
func TestLoginWithGoogle(t *testing.T) {
	h, users := loginHandlers(t)
	email := "hq-google@example.com"
	if err := users.Save(t.Context(), email, auth.SignInGoogle); err != nil {
		t.Fatal(err)
	}
	idToken := authtest.SignInWithGoogle(t, email)

	status, body, _ := doLogin(t, h, idToken)
	if status != http.StatusOK || body.Token == "" || string(body.Email) != email {
		t.Fatalf("得た: %d %+v", status, body)
	}
}

// T-178: テスト用アカウントのメール・パスワードでログインすると、200 とトークンが返る
func TestLoginWithPassword(t *testing.T) {
	h, users := loginHandlers(t)
	email, password := uniqueEmail(t), "correct-horse-battery"
	authtest.CreateUser(t, authtest.Client(t), email, password)
	if err := users.Save(t.Context(), email, auth.SignInPassword); err != nil {
		t.Fatal(err)
	}
	idToken := authtest.SignInWithPassword(t, email, password)

	status, body, _ := doLogin(t, h, idToken)
	if status != http.StatusOK || body.Token == "" || string(body.Email) != email {
		t.Fatalf("得た: %d %+v", status, body)
	}
}

// T-179: 許可していない Google アカウント・メールアドレスだと、401 が返る（users に記録がない）
func TestLoginRejectsUnknownAccount(t *testing.T) {
	h, _ := loginHandlers(t)
	idToken := authtest.SignInWithGoogle(t, "not-allowed@example.com")

	status, _, errBody := doLogin(t, h, idToken)
	if status != http.StatusUnauthorized || errBody.Code != api.ErrorCodeInvalidCredentials {
		t.Fatalf("得た: %d %+v", status, errBody)
	}
}

// T-180: 入り方（Google・メール）が users の記録と違うと、401 が返る
func TestLoginRejectsMismatchedSignIn(t *testing.T) {
	h, users := loginHandlers(t)
	email := "hq-password-only@example.com"
	if err := users.Save(t.Context(), email, auth.SignInPassword); err != nil {
		t.Fatal(err)
	}
	// users には password で記録したが、Google でログインしようとする
	idToken := authtest.SignInWithGoogle(t, email)

	status, _, errBody := doLogin(t, h, idToken)
	if status != http.StatusUnauthorized || errBody.Code != api.ErrorCodeInvalidCredentials {
		t.Fatalf("得た: %d %+v", status, errBody)
	}
}
