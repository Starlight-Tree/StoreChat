package http_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"storechat/internal/logging"
)

// capture は、このテストの間のログを、JSON の行として集める。
func capture(t *testing.T) func() []map[string]any {
	t.Helper()
	var out bytes.Buffer
	previous, writer, flags := slog.Default(), log.Writer(), log.Flags()
	slog.SetDefault(slog.New(logging.NewHandler(&out)))
	t.Cleanup(func() {
		slog.SetDefault(previous)
		log.SetOutput(writer)
		log.SetFlags(flags)
	})
	return func() []map[string]any {
		var entries []map[string]any
		for _, text := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
			var entry map[string]any
			if err := json.Unmarshal([]byte(text), &entry); err != nil {
				t.Fatalf("JSON でない行があります: %q", text)
			}
			entries = append(entries, entry)
		}
		out.Reset()
		return entries
	}
}

// T-198: 要求ごとに 1 行のログを出す。500 番台は ERROR。途中で落ちても、500 の返事と、JSON のログが出る
func TestEveryRequestIsLogged(t *testing.T) {
	read := capture(t)

	f := newFake()
	if got := send(f.server(), http.MethodGet, "/inventory?month=2026-11", ""); got.Code != http.StatusOK {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	entries := read()
	if len(entries) != 1 {
		t.Fatalf("1 行ではありません: %v", entries)
	}
	entry := entries[0]
	if entry["severity"] != "INFO" || entry["method"] != "GET" || entry["path"] != "/inventory?month=2026-11" ||
		entry["status"] != float64(200) {
		t.Errorf("得た: %v", entry)
	}
	if _, ok := entry["latency_ms"].(float64); !ok {
		t.Errorf("かかった時間がありません: %v", entry)
	}

	// 失敗の理由はログにだけ出る
	f.fail = errors.New("DB に届かない")
	got := send(f.server(), http.MethodGet, "/inventory", "")
	if got.Code != http.StatusInternalServerError || strings.Contains(got.Body.String(), "DB") {
		t.Errorf("得た: %d %s", got.Code, got.Body)
	}
	entries = read()
	if len(entries) != 2 || entries[0]["severity"] != "ERROR" || entries[0]["error"] != "DB に届かない" ||
		entries[0]["path"] != "/inventory" || entries[1]["severity"] != "ERROR" || entries[1]["status"] != float64(500) {
		t.Errorf("得た: %v", entries)
	}

	f.fail, f.panics = nil, true
	got = send(f.server(), http.MethodGet, "/inventory", "")
	if got.Code != http.StatusInternalServerError || !strings.Contains(got.Body.String(), `"code":"internal"`) {
		t.Errorf("得た: %d %s", got.Code, got.Body)
	}
	entries = read()
	if len(entries) != 2 || entries[0]["severity"] != "ERROR" || entries[0]["error"] != "部品の中で落ちた" ||
		entries[0]["stack"] == "" || entries[0]["stack"] == nil || entries[1]["status"] != float64(500) {
		t.Errorf("得た: %v", entries)
	}
}

// brokenWriter は、相手が接続を切ったあとの返事の書き先。
type brokenWriter struct{ header http.Header }

func (w brokenWriter) Header() http.Header       { return w.header }
func (w brokenWriter) Write([]byte) (int, error) { return 0, errors.New("相手が接続を切った") }
func (w brokenWriter) WriteHeader(int)           {}

// T-200: 返事を書けなかった（相手が切った）ときは、サーバーの失敗（ERROR）にしない
func TestUnsendableReplyIsNotAnError(t *testing.T) {
	read := capture(t)
	request := httptest.NewRequest(http.MethodGet, "/inventory", nil)
	request.Header.Set("Authorization", "Bearer cookie")
	newFake().server().ServeHTTP(brokenWriter{header: http.Header{}}, request)

	entries := read()
	if len(entries) != 2 || entries[0]["severity"] != "WARNING" || entries[1]["severity"] != "INFO" {
		t.Errorf("得た: %v", entries)
	}
}
