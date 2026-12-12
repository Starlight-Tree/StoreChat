package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"storechat/internal/api"
	"storechat/internal/auth"
)

// T-160 T-161: 全体の上限を超えたログインは、パスワードを計算せずに 429 で断り、
// メールアドレスごとの失敗の数には入れない（docs/adr/0025-login-global-limit.md）
func TestLoginOverallLimit(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	attempts := auth.NewAttempts(func() time.Time { return now })
	for range 60 {
		attempts.AllowOverall()
	}
	// users は空のまま。パスワードを計算しようとすると、このテストは止まる
	h := &handlers{attempts: attempts}

	for i := range 15 {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodPost, "/login",
			strings.NewReader(`{"email":"a@example.com","password":"wrong-password"}`))
		h.Login(c)

		var body api.Error
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("%d 回目: 本文が読めません: %v %q", i+1, err, recorder.Body.String())
		}
		if recorder.Code != http.StatusTooManyRequests || body.Code != api.ErrorCodeTooManyRequests ||
			body.Message != "ログインが集まっています。1 分ほど待ってください。" {
			t.Fatalf("%d 回目: 得た: %d %+v", i+1, recorder.Code, body)
		}
	}
	if !attempts.Allow("a@example.com") {
		t.Error("全体の上限で断った試行が、メールアドレスごとの失敗の数に入っています")
	}
}
