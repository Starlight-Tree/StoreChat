package http

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/auth"
	"storechat/internal/authtest"
	"storechat/internal/dbtest"
	"storechat/internal/http/api"
	"storechat/internal/httpkit"
)

// 表示名（docs/adr/0049-display-name.md）。ログインの応答の display_name と、PUT /me/display-name。

// displayNameOnly は、契約のうち、表示名の変更だけを実装したもの。
type displayNameOnly struct {
	api.StrictServerInterface
	handlers *Handlers
}

func (d displayNameOnly) UpdateDisplayName(ctx context.Context, request api.UpdateDisplayNameRequestObject) (api.UpdateDisplayNameResponseObject, error) {
	return d.handlers.UpdateDisplayName(ctx, request)
}

// putDisplayName は、userID でログインした人として、PUT /me/display-name を入口に渡し、状態コードを返す。
func putDisplayName(t *testing.T, h *Handlers, userID int, name string) int {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	body, err := json.Marshal(map[string]string{"display_name": name})
	if err != nil {
		t.Fatal(err)
	}
	c.Request = httptest.NewRequest(http.MethodPut, "/me/display-name", strings.NewReader(string(body)))
	c.Request.Header.Set("Content-Type", "application/json")
	httpkit.SetUserID(c, userID)
	api.NewStrictHandler(displayNameOnly{handlers: h}, nil).UpdateDisplayName(c)
	// 本文のない 204 の状態は、組み立て（Gin）が、処理のあとで書く。ここでは直接呼ぶので、自分で書く
	c.Writer.WriteHeaderNow()
	return recorder.Code
}

func displayNameOf(t *testing.T, pool *pgxpool.Pool, email string) string {
	t.Helper()
	var name string
	if err := pool.QueryRow(t.Context(), "SELECT display_name FROM users WHERE email = $1", email).Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

// beforeAt は、メールアドレスの @ より前。
func beforeAt(email string) string {
	name, _, _ := strings.Cut(email, "@")
	return name
}

// googleUser は、初めての Google アカウントとしてログインして、users の行を作り、その人の番号を返す。
func googleUser(t *testing.T, h *Handlers, users interface {
	UserOf(ctx context.Context, email string) (int, string, error)
}, email string) int {
	t.Helper()
	if status, _, _ := doLogin(t, h, authtest.SignInWithGoogle(t, email)); status != http.StatusOK {
		t.Fatalf("ログインできません: %d", status)
	}
	id, _, err := users.UserOf(t.Context(), email)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// T-378: 初めての Google アカウントでログインすると、表示名がメールの @ より前で登録され、応答の display_name に返る
func TestFirstGoogleLoginRegistersDisplayName(t *testing.T) {
	pool := dbtest.New(t)
	h, _ := loginHandlersOn(t, pool)
	email := uniqueEmail(t)

	status, body, _ := doLogin(t, h, authtest.SignInWithGoogle(t, email))
	want := beforeAt(email)
	if status != http.StatusOK || body.DisplayName != want {
		t.Fatalf("得た: %d %q。期待: %q", status, body.DisplayName, want)
	}
	if got := displayNameOf(t, pool, email); got != want {
		t.Fatalf("保存した表示名: %q。期待: %q", got, want)
	}
}

// T-378: @ より前が 50 文字を超えるときは、50 文字までにする
func TestFirstGoogleLoginShortensALongDisplayName(t *testing.T) {
	pool := dbtest.New(t)
	h, _ := loginHandlersOn(t, pool)
	email := strings.Repeat("a", 60) + "@example.com"

	status, body, _ := doLogin(t, h, authtest.SignInWithGoogle(t, email))
	want := strings.Repeat("a", 50)
	if status != http.StatusOK || body.DisplayName != want {
		t.Fatalf("得た: %d %q。期待: %q", status, body.DisplayName, want)
	}
}

// T-379: 2 回目からのログインでは、保存した表示名を変えない
func TestLaterLoginsKeepTheDisplayName(t *testing.T) {
	pool := dbtest.New(t)
	h, _ := loginHandlersOn(t, pool)
	email := uniqueEmail(t)
	if status, _, _ := doLogin(t, h, authtest.SignInWithGoogle(t, email)); status != http.StatusOK {
		t.Fatalf("ログインできません: %d", status)
	}
	if _, err := pool.Exec(t.Context(), "UPDATE users SET display_name = $1 WHERE email = $2", "山田 太郎", email); err != nil {
		t.Fatal(err)
	}

	status, body, _ := doLogin(t, h, authtest.SignInWithGoogle(t, email))
	if status != http.StatusOK || body.DisplayName != "山田 太郎" {
		t.Fatalf("得た: %d %q", status, body.DisplayName)
	}
	if got := displayNameOf(t, pool, email); got != "山田 太郎" {
		t.Fatalf("保存した表示名が変わりました: %q", got)
	}
}

// T-380: seed で名前を指定したテストアカウントは、その名前でログインの応答に返る。指定しなければ @ より前
func TestSeededDisplayNameIsReturnedOnLogin(t *testing.T) {
	pool := dbtest.New(t)
	h, users := loginHandlersOn(t, pool)
	named, plain, password := uniqueEmail(t), uniqueEmail(t), "correct-horse-battery"
	for _, email := range []string{named, plain} {
		authtest.CreateUser(t, authtest.Client(t), email, password)
		if err := users.Save(t.Context(), email, auth.SignInPassword); err != nil {
			t.Fatal(err)
		}
	}
	if err := users.SaveDisplayName(t.Context(), named, "Admin"); err != nil {
		t.Fatal(err)
	}

	for email, want := range map[string]string{named: "Admin", plain: beforeAt(plain)} {
		status, body, _ := doLogin(t, h, authtest.SignInWithPassword(t, email, password))
		if status != http.StatusOK || body.DisplayName != want {
			t.Errorf("%s: 得た: %d %q。期待: %q", email, status, body.DisplayName, want)
		}
	}
}

// T-381: Google で入った人は、表示名を変えられる（前後の空白は除く）。次のログインの応答にも、新しい名前が返る
func TestGoogleUserCanChangeTheDisplayName(t *testing.T) {
	pool := dbtest.New(t)
	h, users := loginHandlersOn(t, pool)
	email := uniqueEmail(t)
	id := googleUser(t, h, users, email)

	if got := putDisplayName(t, h, id, "  山田 太郎  "); got != http.StatusNoContent {
		t.Fatalf("変えたときの状態: %d", got)
	}
	if got := displayNameOf(t, pool, email); got != "山田 太郎" {
		t.Fatalf("保存した表示名: %q", got)
	}

	// 50 文字ちょうどは通る
	long := strings.Repeat("あ", 50)
	if got := putDisplayName(t, h, id, long); got != http.StatusNoContent {
		t.Fatalf("50 文字のときの状態: %d", got)
	}
	status, body, _ := doLogin(t, h, authtest.SignInWithGoogle(t, email))
	if status != http.StatusOK || body.DisplayName != long {
		t.Fatalf("次のログインの応答: %d %q", status, body.DisplayName)
	}
}

// T-382: 空・51 文字以上・制御文字を含む名前は、400 で断り、名前は変わらない
func TestInvalidDisplayNamesAreRejected(t *testing.T) {
	pool := dbtest.New(t)
	h, users := loginHandlersOn(t, pool)
	email := uniqueEmail(t)
	id := googleUser(t, h, users, email)
	before := displayNameOf(t, pool, email)

	for name, value := range map[string]string{
		"空":          "",
		"空白だけ":       "   ",
		"51 文字":      strings.Repeat("あ", 51),
		"改行を含む":      "山田\n太郎",
		"タブを含む":      "山田\t太郎",
		"NUL を含む":    "山田\x00太郎",
		"前後の空白を除いて空": " \t ",
	} {
		if got := putDisplayName(t, h, id, value); got != http.StatusBadRequest {
			t.Errorf("%s: 状態は 400 のはずが %d", name, got)
		}
	}
	if after := displayNameOf(t, pool, email); after != before {
		t.Fatalf("表示名が変わりました: %q → %q", before, after)
	}
}

// T-383: メール・パスワードのアカウントが表示名を変えようとすると、403 で断り、名前は変わらない
func TestPasswordAccountCannotChangeTheDisplayName(t *testing.T) {
	pool := dbtest.New(t)
	h, users := loginHandlersOn(t, pool)
	email := uniqueEmail(t)
	if err := users.Save(t.Context(), email, auth.SignInPassword); err != nil {
		t.Fatal(err)
	}
	id, _, err := users.UserOf(t.Context(), email)
	if err != nil {
		t.Fatal(err)
	}

	if got := putDisplayName(t, h, id, "書き換え"); got != http.StatusForbidden {
		t.Fatalf("状態は 403 のはずが %d", got)
	}
	if got := displayNameOf(t, pool, email); got != beforeAt(email) {
		t.Fatalf("表示名が変わりました: %q", got)
	}
}
