package chat_test

import (
	"context"
	"errors"
	"testing"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"

	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
)

// 使ったトークンも返す、AI の代わり
type tokenAI struct {
	decision chat.Decision
	err      error
}

func (a tokenAI) Choose(context.Context, string, chat.DataPeriod) (chat.Decision, chat.Tokens, error) {
	return a.decision, chat.Tokens{Model: "claude-haiku-5-5", Input: 120, Output: 30}, a.err
}

func attributes(span tracetest.SpanStub) map[string]attribute.Value {
	found := map[string]attribute.Value{}
	for _, item := range span.Attributes {
		found[string(item.Key)] = item.Value
	}
	return found
}

// 送り先を決めた（トレースの部品を入れた）ときだけ、質問 1 つが 1 つの流れとして残る。
// 入れなければ、何も記録しない（既存のテストが、その状態で通っている）
func TestTrace(t *testing.T) {
	sales := analyticspg.NewSales(dbtest.WithFixture(t))
	record := func(t *testing.T) *tracetest.InMemoryExporter {
		exporter := tracetest.NewInMemoryExporter()
		otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter)))
		t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })
		return exporter
	}

	t.Run("答えた質問は、全体の流れと、AI を呼んだ部分が残る", func(t *testing.T) {
		exporter := record(t)
		ai := tokenAI{decision: choose("get_sales", `{"group_by":["month","store"]}`)}
		if _, err := chat.NewService(chat.Options{AI: ai, Sales: sales}).Answer(context.Background(), 1, "月別の店舗売上を見せて"); err != nil {
			t.Fatal(err)
		}
		spans := map[string]tracetest.SpanStub{}
		for _, span := range exporter.GetSpans() {
			spans[span.Name] = span
		}
		root, ask := spans["chat.answer"], spans["chat.choose"]
		if root.Name == "" || ask.Name == "" {
			t.Fatalf("流れが足りません: %v", spans)
		}
		if ask.Parent.SpanID() != root.SpanContext.SpanID() {
			t.Error("AI を呼んだ部分が、全体の流れの中にありません")
		}
		got := attributes(root)
		if got["storechat.question"].AsString() != "月別の店舗売上を見せて" || got["storechat.outcome"].AsString() != "answered" {
			t.Errorf("全体の流れの属性: %v", got)
		}
		if got["mlflow.spanInputs"].AsString() == "" || got["mlflow.spanOutputs"].AsString() == "" {
			t.Errorf("MLflow の画面に出す入力と出力がありません: %v", got)
		}
		asked := attributes(ask)
		if asked["gen_ai.request.model"].AsString() != "claude-haiku-5-5" || asked["gen_ai.usage.input_tokens"].AsInt64() != 120 ||
			asked["gen_ai.usage.output_tokens"].AsInt64() != 30 || asked["storechat.tool"].AsString() != "get_sales" {
			t.Errorf("AI を呼んだ部分の属性: %v", asked)
		}
	})

	t.Run("AI を呼べなかった質問は、エラーとして残る", func(t *testing.T) {
		exporter := record(t)
		ai := tokenAI{err: errors.New("つながりません")}
		if _, err := chat.NewService(chat.Options{AI: ai, Sales: sales}).Answer(context.Background(), 1, "質問"); err == nil {
			t.Fatal("エラーになるはずです")
		}
		for _, span := range exporter.GetSpans() {
			if span.Name == "chat.answer" {
				if span.Status.Code != 1 /* codes.Error */ || attributes(span)["storechat.outcome"].AsString() != "error" {
					t.Errorf("エラーが残っていません: %v %v", span.Status, attributes(span))
				}
				return
			}
		}
		t.Fatal("全体の流れがありません")
	})
}
