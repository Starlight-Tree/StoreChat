package chat

import (
	"context"
	"encoding/json"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

// トレースの送り先が決まっていなければ（本番）、これらは何も記録しない（internal/telemetry。docs/adr/0054-mlflow-evals.md）。
// 属性の名前は、OpenTelemetry の GenAI の決まり（まだ実験の段階）に合わせている。版が変わったら、名前を見直す。

func tracer() trace.Tracer { return otel.Tracer("storechat/chat") }

// startAnswer は、質問 1 つぶんの流れを始める。
func startAnswer(ctx context.Context, conversation, question string) (context.Context, trace.Span) {
	return tracer().Start(ctx, "chat.answer", trace.WithAttributes(
		attribute.String("storechat.question", question),
		attribute.Bool("storechat.followup", conversation != ""),
	))
}

// endAnswer は、質問の流れを閉じる。MLflow の画面に出す入力と出力（mlflow.spanInputs・mlflow.spanOutputs）も付ける。
func endAnswer(span trace.Span, question string, reply Reply, err error) {
	defer span.End()
	if !span.IsRecording() {
		return
	}
	outcome := string(reply.Outcome)
	if err != nil {
		outcome = "error"
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	input, _ := json.Marshal(map[string]string{"question": question})
	output, _ := json.Marshal(map[string]string{"outcome": outcome, "message": reply.Message})
	span.SetAttributes(
		attribute.String("storechat.outcome", outcome),
		attribute.String("mlflow.spanInputs", string(input)),
		attribute.String("mlflow.spanOutputs", string(output)),
	)
}

// markVerified は、確かめ済みの質問の登録で道具を決めた印を、質問の流れに付ける（docs/adr/0084-verified-questions.md）。
// AI は呼んでいないので、chat.choose の部分は残らない。
func markVerified(ctx context.Context, decision Decision) {
	trace.SpanFromContext(ctx).SetAttributes(attribute.Bool("storechat.verified", true), attribute.String("storechat.tool", decision.Tool))
}

// startChoose は、AI に道具を選ばせる部分を始める。
func startChoose(ctx context.Context) (context.Context, trace.Span) {
	return tracer().Start(ctx, "chat.choose", trace.WithAttributes(attribute.String("gen_ai.operation.name", "chat")))
}

// endChoose は、AI を呼んだ部分を閉じる。使ったモデルとトークンの数、選ばれた道具を付ける。
func endChoose(span trace.Span, decision Decision, tokens Tokens, err error) {
	defer span.End()
	if !span.IsRecording() {
		return
	}
	span.SetAttributes(
		attribute.String("gen_ai.request.model", tokens.Model),
		attribute.Int("gen_ai.usage.input_tokens", tokens.Input),
		attribute.Int("gen_ai.usage.output_tokens", tokens.Output),
		attribute.String("storechat.tool", decision.Tool),
	)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
}
