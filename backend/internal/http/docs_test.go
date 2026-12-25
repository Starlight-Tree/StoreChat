package http_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	httpapi "storechat/internal/http"
)

// docsPageOf は、ログインなしで GET /docs を呼んだ本文。
func docsPageOf(t *testing.T, login *httpapi.DocsLogin) string {
	t.Helper()
	options := newFake().options()
	options.DocsLogin = login
	recorder := httptest.NewRecorder()
	httpapi.New(options).ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/docs", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("/docs が開けません: %d %s", recorder.Code, recorder.Body)
	}
	return recorder.Body.String()
}

// T-232: 設定があれば、/docs の試し打ちは、デモ口座で自動でログインする。設定が無ければ、ログインは手で行う（docs/adr/0022-api-docs-try-it.md）
func TestDocsPageLogsInWhenConfigured(t *testing.T) {
	if body := docsPageOf(t, nil); !strings.Contains(body, "var login = null") {
		t.Errorf("設定が無いのに、ログインの設定が入っています")
	}

	body := docsPageOf(t, &httpapi.DocsLogin{APIKey: "web-key", Email: "demo@example.com", Password: "p</script><script>alert(1)", EmulatorHost: "localhost:9099"})
	for _, want := range []string{`"apiKey":"web-key"`, `"email":"demo@example.com"`, `"emulatorHost":"localhost:9099"`} {
		if !strings.Contains(body, want) {
			t.Errorf("本文に %s がありません", want)
		}
	}
	// 値に </script> があっても、スクリプトを閉じて別のスクリプトを差し込めない
	if strings.Contains(body, "</script><script>alert(1)") {
		t.Errorf("パスワードの値が、そのまま HTML に入っています")
	}
}

// T-548: 本番（Auth エミュレーターを使わないとき）は、ログインの設定の JSON に、エミュレーターの項目を出さない
func TestDocsLoginLeavesOutTheEmulatorInProduction(t *testing.T) {
	body := docsPageOf(t, &httpapi.DocsLogin{APIKey: "web-key", Email: "demo@example.com", Password: "password1"})
	if want := `var login = {"apiKey":"web-key","email":"demo@example.com","password":"password1"}`; !strings.Contains(body, want) {
		t.Errorf("本文に %s がありません", want)
	}
}
