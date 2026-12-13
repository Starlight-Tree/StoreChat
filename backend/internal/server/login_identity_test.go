package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/api"
	authadapter "storechat/internal/auth"
	"storechat/internal/authtest"
	"storechat/internal/dbtest"
	"storechat/internal/domain/auth"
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

func loginHandlers(t *testing.T) (*handlers, *authadapter.Users) {
	t.Helper()
	return loginHandlersOn(t, dbtest.New(t))
}

// loginHandlersOn は、users の行を確かめるテストのために、pool を外から渡す。
func loginHandlersOn(t *testing.T, pool *pgxpool.Pool) (*handlers, *authadapter.Users) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	users := authadapter.NewUsers(pool)
	platform := authtest.Platform(t)
	attempts := authadapter.NewAttempts(time.Now)
	return &handlers{users: users, platform: platform, attempts: attempts}, users
}

// userRow は、email の users の行（入り方・役割・担当の店舗）と、行の数を返す。
func userRow(t *testing.T, pool *pgxpool.Pool, email string) (signIn, role string, storeID *int, count int) {
	t.Helper()
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM users WHERE email = $1", email).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		return "", "", nil, count
	}
	if err := pool.QueryRow(t.Context(), "SELECT sign_in, role, store_id::int FROM users WHERE email = $1", email).
		Scan(&signIn, &role, &storeID); err != nil {
		t.Fatal(err)
	}
	return signIn, role, storeID, count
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

// T-179: 登録のないメールアドレスとパスワードだと、401 が返る（users に記録がない。自動では作らない）
func TestLoginRejectsUnknownPasswordAccount(t *testing.T) {
	pool := dbtest.New(t)
	h, _ := loginHandlersOn(t, pool)
	email, password := uniqueEmail(t), "correct-horse-battery"
	authtest.CreateUser(t, authtest.Client(t), email, password)
	idToken := authtest.SignInWithPassword(t, email, password)

	status, _, errBody := doLogin(t, h, idToken)
	if status != http.StatusUnauthorized || errBody.Code != api.ErrorCodeInvalidCredentials {
		t.Fatalf("得た: %d %+v", status, errBody)
	}
	if _, _, _, count := userRow(t, pool, email); count != 0 {
		t.Fatalf("users に行ができています: %d", count)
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

// T-187: 初めての Google アカウントでログインすると、200 が返り、users に、本部・Google の行ができる
func TestLoginRegistersNewGoogleAccount(t *testing.T) {
	pool := dbtest.New(t)
	h, _ := loginHandlersOn(t, pool)
	email := uniqueEmail(t)
	idToken := authtest.SignInWithGoogle(t, email)

	status, body, _ := doLogin(t, h, idToken)
	if status != http.StatusOK || body.Token == "" || string(body.Email) != email || body.SignIn != api.Google {
		t.Fatalf("得た: %d %+v", status, body)
	}
	signIn, role, storeID, count := userRow(t, pool, email)
	if count != 1 || signIn != auth.SignInGoogle || role != "hq" || storeID != nil {
		t.Fatalf("users の行: 数 %d、入り方 %q、役割 %q、店舗 %v", count, signIn, role, storeID)
	}
}

// loginStatus は、t を使わずにログインして、状態コードだけを返す（同時に流すテスト用）。
func loginStatus(h *handlers, idToken string) int {
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"id_token":"`+idToken+`"}`))
	h.Login(c)
	return recorder.Code
}

// T-188: 同じ Google アカウントで何度ログインしても、users の行は 1 つのまま。同時に届いても 1 つ
func TestLoginRegistersGoogleAccountOnce(t *testing.T) {
	pool := dbtest.New(t)
	h, _ := loginHandlersOn(t, pool)
	email := uniqueEmail(t)
	idToken := authtest.SignInWithGoogle(t, email)

	statuses := make([]int, 8)
	var wg sync.WaitGroup
	for i := range statuses {
		wg.Add(1)
		go func() {
			defer wg.Done()
			statuses[i] = loginStatus(h, idToken)
		}()
	}
	wg.Wait()
	statuses = append(statuses, loginStatus(h, idToken)) // 登録が済んだあとの、もう 1 回

	for i, status := range statuses {
		if status != http.StatusOK {
			t.Fatalf("%d 回目: %d（全体 %v）", i+1, status, statuses)
		}
	}
	if _, _, _, count := userRow(t, pool, email); count != 1 {
		t.Fatalf("users の行の数: %d", count)
	}
}

// T-189: 店長として登録してある Google アカウントは、ログインしても店長のまま
func TestLoginKeepsGoogleManager(t *testing.T) {
	pool := dbtest.WithFixture(t)
	h, users := loginHandlersOn(t, pool)
	email := uniqueEmail(t)
	if err := users.SaveManager(t.Context(), email, auth.SignInGoogle, 1); err != nil {
		t.Fatal(err)
	}
	idToken := authtest.SignInWithGoogle(t, email)

	status, body, _ := doLogin(t, h, idToken)
	if status != http.StatusOK || body.Token == "" {
		t.Fatalf("得た: %d %+v", status, body)
	}
	signIn, role, storeID, count := userRow(t, pool, email)
	if count != 1 || signIn != auth.SignInGoogle || role != "manager" || storeID == nil || *storeID != 1 {
		t.Fatalf("users の行: 数 %d、入り方 %q、役割 %q、店舗 %v", count, signIn, role, storeID)
	}
}

// lastLoginAt は、email の users の最後のログインの時刻を返す。
func lastLoginAt(t *testing.T, pool *pgxpool.Pool, email string) time.Time {
	t.Helper()
	var at time.Time
	if err := pool.QueryRow(t.Context(), "SELECT last_login_at FROM users WHERE email = $1", email).Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}

// T-190: ログインすると、users の最後のログインの時刻が新しくなる（登録のときも、2 回目からも）
func TestLoginUpdatesLastLoginAt(t *testing.T) {
	pool := dbtest.New(t)
	h, _ := loginHandlersOn(t, pool)
	email := uniqueEmail(t)
	idToken := authtest.SignInWithGoogle(t, email)
	recent := func(at time.Time) bool { return time.Since(at) < time.Minute && time.Since(at) > -time.Minute }

	if status, _, _ := doLogin(t, h, idToken); status != http.StatusOK {
		t.Fatalf("初めてのログイン: %d", status)
	}
	if at := lastLoginAt(t, pool, email); !recent(at) {
		t.Errorf("登録のときの最後のログイン: %v（今のはず）", at)
	}

	// 30 日前のログインだったことにして、もう一度入る
	if _, err := pool.Exec(t.Context(), "UPDATE users SET last_login_at = now() - interval '30 days' WHERE email = $1", email); err != nil {
		t.Fatal(err)
	}
	if status, _, _ := doLogin(t, h, idToken); status != http.StatusOK {
		t.Fatalf("2 回目のログイン: %d", status)
	}
	if at := lastLoginAt(t, pool, email); !recent(at) {
		t.Errorf("2 回目の最後のログイン: %v（今のはず）", at)
	}
}
