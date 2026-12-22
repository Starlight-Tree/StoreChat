package telemetry_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"storechat/internal/telemetry"
)

func reset(t *testing.T) {
	t.Helper()
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })
}

func TestSetup(t *testing.T) {
	t.Run("送り先がなければ、何もしない", func(t *testing.T) {
		reset(t)
		t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")
		t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "")
		shutdown, err := telemetry.Setup(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if err := shutdown(context.Background()); err != nil {
			t.Errorf("止めるのに失敗しました: %v", err)
		}
		if _, ok := otel.GetTracerProvider().(*sdktrace.TracerProvider); ok {
			t.Error("送り先がないのに、トレースの部品が入っています")
		}
	})

	t.Run("送り先があれば、OTLP/HTTP で送る（実験の番号のヘッダーも付く）", func(t *testing.T) {
		reset(t)
		type seen struct {
			path, experiment, contentType string
			size                          int
		}
		got := make(chan seen, 4)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			body, _ := io.ReadAll(r.Body)
			got <- seen{r.URL.Path, r.Header.Get("x-mlflow-experiment-id"), r.Header.Get("Content-Type"), len(body)}
			w.WriteHeader(http.StatusOK)
		}))
		defer server.Close()
		t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", server.URL+"/v1/traces")
		t.Setenv("OTEL_EXPORTER_OTLP_TRACES_HEADERS", "x-mlflow-experiment-id=7")

		shutdown, err := telemetry.Setup(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		_, span := otel.Tracer("test").Start(context.Background(), "確かめ")
		span.End()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdown(ctx); err != nil { // 止めるときに、たまっている分を送る
			t.Fatal(err)
		}
		select {
		case request := <-got:
			if request.path != "/v1/traces" || request.experiment != "7" || request.contentType != "application/x-protobuf" || request.size == 0 {
				t.Errorf("送られた中身が違います: %+v", request)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("トレースが届きません")
		}
	})
}
