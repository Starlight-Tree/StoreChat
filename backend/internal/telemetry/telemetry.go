// Package telemetry は、トレースの送り先を決める（docs/adr/0054-mlflow-evals.md）。
//
// 環境変数 OTEL_EXPORTER_OTLP_TRACES_ENDPOINT（または OTEL_EXPORTER_OTLP_ENDPOINT）が無ければ、何もしない（本番はこれ）。
// あれば OTLP/HTTP（protobuf）で送る。手元で MLflow に送るときは、MLflow の受け取り口 /v1/traces と、
// ヘッダー OTEL_EXPORTER_OTLP_TRACES_HEADERS=x-mlflow-experiment-id=<実験の番号> を指定する。
package telemetry

import (
	"context"
	"fmt"
	"os"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// Setup は、環境変数に送り先があれば、トレースを送る部品を入れる。返す関数は、止めるときに呼ぶ（たまっている分を送る）。
// 送り先が無ければ、何もせず、何もしない関数を返す。
func Setup(ctx context.Context) (shutdown func(context.Context) error, err error) {
	nothing := func(context.Context) error { return nil }
	if os.Getenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT") == "" && os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") == "" {
		return nothing, nil
	}
	exporter, err := otlptracehttp.New(ctx)
	if err != nil {
		return nothing, fmt.Errorf("トレースの送り先を作れません: %w", err)
	}
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", "storechat-api"))),
	)
	otel.SetTracerProvider(provider)
	return provider.Shutdown, nil
}
