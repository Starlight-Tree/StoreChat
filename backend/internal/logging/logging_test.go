package logging_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"storechat/internal/logging"
)

// line は、書かれた 1 行だけの JSON を読む。
func line(t *testing.T, out *bytes.Buffer) map[string]any {
	t.Helper()
	text := out.String()
	if strings.Count(text, "\n") != 1 {
		t.Fatalf("1 行ではありません: %q", text)
	}
	var entry map[string]any
	if err := json.Unmarshal([]byte(text), &entry); err != nil {
		t.Fatalf("JSON ではありません: %v %q", err, text)
	}
	out.Reset()
	return entry
}

// T-196: ログは 1 行の JSON で、severity・message・time を持つ（docs/adr/0034-modern-practices.md）
func TestLogsAreOneLineOfJSONWithSeverity(t *testing.T) {
	var out bytes.Buffer
	logger := slog.New(logging.NewHandler(&out))

	for severity, write := range map[string]func(string, ...any){
		"INFO": logger.Info, "WARNING": logger.Warn, "ERROR": logger.Error,
	} {
		write("記録できません", "error", errors.New("1 行目\n2 行目"))
		entry := line(t, &out)
		if entry["severity"] != severity || entry["message"] != "記録できません" || entry["error"] != "1 行目\n2 行目" {
			t.Errorf("%s: 得た: %v", severity, entry)
		}
		if _, err := time.Parse(time.RFC3339Nano, entry["time"].(string)); err != nil {
			t.Errorf("%s: 時刻が読めません: %v", severity, entry["time"])
		}
		if _, ok := entry["level"]; ok {
			t.Errorf("%s: level が残っています: %v", severity, entry)
		}
	}
}

// T-197: 要求の中で出したログには、メソッド・パス・追跡の番号が付く。番号がないときは付けない
func TestLogsCarryTheRequest(t *testing.T) {
	var out bytes.Buffer
	logger := slog.New(logging.NewHandler(&out))
	const id = "105445aa7843bc8bf206b12000100000"

	ctx := logging.WithRequest(context.Background(), logging.Request{
		Method: "GET", Path: "/sales", Trace: logging.Trace("my-project", id+"/1;o=1")})
	// 要求の context から作った context（取り消さない・値を足す）でも付く
	logger.With("tool", "get_sales").ErrorContext(context.WithoutCancel(ctx), "失敗")
	entry := line(t, &out)
	if entry["method"] != "GET" || entry["path"] != "/sales" || entry["tool"] != "get_sales" ||
		entry["logging.googleapis.com/trace"] != "projects/my-project/traces/"+id {
		t.Errorf("得た: %v", entry)
	}

	logger.InfoContext(context.Background(), "要求の外")
	if entry := line(t, &out); entry["method"] != nil || entry["logging.googleapis.com/trace"] != nil {
		t.Errorf("要求の外なのに付いています: %v", entry)
	}

	for name, trace := range map[string]string{
		"プロジェクトがない": logging.Trace("", id+"/1"),
		"ヘッダーがない":   logging.Trace("my-project", ""),
		"番号の形が違う":   logging.Trace("my-project", "../x/1"),
	} {
		if trace != "" {
			t.Errorf("%s: 得た: %q", name, trace)
		}
	}
}
