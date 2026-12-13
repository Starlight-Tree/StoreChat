// Package logging は、ログを、Cloud Logging が読む名前の 1 行の JSON にする（docs/adr/0034-modern-practices.md）。
// ログを出す側は、標準の log/slog を呼ぶだけで、このパッケージを使わない。
package logging

import (
	"context"
	"io"
	"log/slog"
	"os"
	"regexp"
	"strings"
)

// Request は、要求の中で出したログに添える情報。
type Request struct {
	Method string
	Path   string
	Trace  string // Trace で作る。空なら添えない
}

type key struct{}

// WithRequest は、request を持つ context を返す。この context で出したログに、request が添えられる。
func WithRequest(ctx context.Context, request Request) context.Context {
	return context.WithValue(ctx, key{}, request)
}

var traceID = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Trace は、Cloud Run が付ける X-Cloud-Trace-Context ヘッダー（「番号/…」）を、
// logging.googleapis.com/trace の値にする。プロジェクトがないか、番号の形が違えば空。
func Trace(projectID, header string) string {
	id, _, _ := strings.Cut(header, "/")
	if projectID == "" || !traceID.MatchString(id) {
		return ""
	}
	return "projects/" + projectID + "/traces/" + id
}

// Setup は、このプロセスのログを、標準エラー出力への JSON にする。標準の log で出るもの（ほかの部品の分）も、同じ形になる。
func Setup() { slog.SetDefault(slog.New(NewHandler(os.Stderr))) }

// Fatal は、続けられない理由を出して、終わる。
func Fatal(err error) {
	slog.Error("終了します", "error", err)
	os.Exit(1)
}

// NewHandler は、w に 1 行の JSON を書く。
func NewHandler(w io.Writer) slog.Handler {
	return handler{slog.NewJSONHandler(w, &slog.HandlerOptions{ReplaceAttr: cloudNames})}
}

// cloudNames は、level と msg を、Cloud Logging が読む severity と message にする。
func cloudNames(groups []string, attr slog.Attr) slog.Attr {
	if len(groups) > 0 {
		return attr
	}
	switch attr.Key {
	case slog.LevelKey:
		if level, ok := attr.Value.Any().(slog.Level); ok {
			name := level.String()
			if level == slog.LevelWarn {
				name = "WARNING"
			}
			return slog.String("severity", name)
		}
	case slog.MessageKey:
		attr.Key = "message"
	}
	return attr
}

type handler struct{ slog.Handler }

func (h handler) Handle(ctx context.Context, record slog.Record) error {
	if request, ok := ctx.Value(key{}).(Request); ok {
		record = record.Clone()
		record.AddAttrs(slog.String("method", request.Method), slog.String("path", request.Path))
		if request.Trace != "" {
			record.AddAttrs(slog.String("logging.googleapis.com/trace", request.Trace))
		}
	}
	return h.Handler.Handle(ctx, record)
}

func (h handler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return handler{h.Handler.WithAttrs(attrs)}
}

func (h handler) WithGroup(name string) slog.Handler { return handler{h.Handler.WithGroup(name)} }
