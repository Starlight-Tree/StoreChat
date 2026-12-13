package http

import (
	"fmt"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/gin-gonic/gin"

	"storechat/internal/httpkit"
	"storechat/internal/logging"
)

// logRequests は、要求の情報を context に持たせ、要求ごとに 1 行のログを出す（docs/adr/0034-modern-practices.md）。
func logRequests(projectID string) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		if c.Request.URL.RawQuery != "" {
			path += "?" + c.Request.URL.RawQuery
		}
		c.Request = c.Request.WithContext(logging.WithRequest(c.Request.Context(), logging.Request{
			Method: c.Request.Method, Path: path, Trace: logging.Trace(projectID, c.GetHeader("X-Cloud-Trace-Context")),
		}))
		c.Next()
		level := slog.LevelInfo
		if c.Writer.Status() >= http.StatusInternalServerError {
			level = slog.LevelError
		}
		slog.LogAttrs(c.Request.Context(), level, "要求", slog.Int("status", c.Writer.Status()),
			slog.Float64("latency_ms", float64(time.Since(start).Microseconds())/1000))
	}
}

// recoverPanics は、途中で落ちても、500 を返して、JSON のログを出す。
func recoverPanics() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, recovered any) {
		slog.ErrorContext(c.Request.Context(), "途中で落ちました",
			"error", fmt.Sprint(recovered), "stack", string(debug.Stack()))
		httpkit.InternalFailure(c)
	})
}
