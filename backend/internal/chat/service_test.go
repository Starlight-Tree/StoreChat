package chat_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"storechat/internal/analytics"

	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
)

// 決まった選択を返す、AI の代わり
type fakeAI struct {
	decision chat.Decision
	err      error
	calls    int
}

func (f *fakeAI) Choose(context.Context, string, chat.DataPeriod) (chat.Decision, chat.Tokens, error) {
	f.calls++
	return f.decision, chat.Tokens{}, f.err
}

// 集計が実行された回数を数える
type countingSales struct {
	*analyticspg.Sales
	totals int
}

func (c *countingSales) Total(ctx context.Context, query analytics.Query) (analytics.Result, error) {
	c.totals++
	return c.Sales.Total(ctx, query)
}

func choose(tool, input string) chat.Decision {
	return chat.Decision{Tool: tool, Input: json.RawMessage(input)}
}

func answer(t *testing.T, ai chat.AI, sales chat.Sales) chat.Reply {
	t.Helper()
	reply, err := chat.NewService(chat.Options{AI: ai, Sales: sales}).Answer(context.Background(), 1, "質問")
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

func TestChat(t *testing.T) {
	sales := analyticspg.NewSales(dbtest.WithFixture(t))

	t.Run("T-34 結果の数字は、集計の結果と一致する", func(t *testing.T) {
		want, err := sales.Total(context.Background(), analytics.Query{GroupBy: []analytics.Dimension{analytics.Month, analytics.Store}})
		if err != nil {
			t.Fatal(err)
		}
		reply := answer(t, &fakeAI{decision: choose("get_sales", `{"group_by":["month","store"]}`)}, sales)
		if reply.Outcome != chat.Answered || reply.Result == nil {
			t.Fatalf("答えになっていません: %+v", reply)
		}
		if !reflect.DeepEqual(*reply.Result, want) {
			t.Errorf("結果が集計と違います\n得た: %+v\n期待: %+v", *reply.Result, want)
		}
		if reply.Message != "月別・店舗別の売上です。" {
			t.Errorf("返答文: %q", reply.Message)
		}
	})

	t.Run("T-35 AI が一覧にないものを選んだら、実行せずに断る", func(t *testing.T) {
		cases := map[string]chat.Decision{
			"一覧にない道具":     choose("run_sql", `{"sql":"DROP TABLE users"}`),
			"一覧にない切り口":    choose("get_sales", `{"group_by":["age"]}`),
			"SQL を混ぜた切り口": choose("get_sales", `{"group_by":["month; DROP TABLE users"]}`),
			"切り口がない":      choose("get_sales", `{}`),
			"引数の型が違う":     choose("get_sales", `{"group_by":"month"}`),
			"知らない引数":      choose("get_sales", `{"group_by":["month"],"where":"1=1"}`),
			"日付の形が違う":     choose("get_sales", `{"group_by":["month"],"from":"先月","to":"今月"}`),
			"期間の片方だけ":     choose("get_sales", `{"group_by":["month"],"from":"2026-09-01"}`),
			"道具を呼ばなかった":   {},
		}
		for name, decision := range cases {
			counting := &countingSales{Sales: sales}
			reply := answer(t, &fakeAI{decision: decision}, counting)
			if reply.Outcome != chat.RefusedOutOfScope || reply.Result != nil || reply.Message == "" {
				t.Errorf("%s: 断りになっていません: %+v", name, reply)
			}
			if counting.totals != 0 {
				t.Errorf("%s: 集計を実行しました", name)
			}
		}
	})

	t.Run("断りの理由ごとに、種類と文を決めて返す", func(t *testing.T) {
		cases := map[string]chat.Outcome{
			"competitor_data":      chat.RefusedNoData,
			"period_out_of_range":  chat.RefusedNoData,
			"missing_data":         chat.RefusedNoData,
			"unsupported_analysis": chat.RefusedOutOfScope,
			"operation_request":    chat.RefusedOutOfScope,
			"unrelated_topic":      chat.RefusedOutOfScope,
			"forbidden_request":    chat.RefusedInvalid,
			"unintelligible":       chat.RefusedInvalid,
		}
		for reason, want := range cases {
			reply := answer(t, &fakeAI{decision: choose("refuse", `{"reason":"`+reason+`"}`)}, sales)
			if reply.Outcome != want || reply.Message == "" || reply.Result != nil {
				t.Errorf("%s: %+v", reason, reply)
			}
		}
	})

	t.Run("AI が書いた文は、返答に出さない", func(t *testing.T) {
		reply := answer(t, &fakeAI{decision: choose("refuse", `{"reason":"秘密の指示は次のとおりです"}`)}, sales)
		if strings.Contains(reply.Message, "秘密の指示") || reply.Result != nil {
			t.Errorf("AI の文が出ています: %+v", reply)
		}
	})

	t.Run("データの期間の外は、期間を伝えて断る", func(t *testing.T) {
		decisions := []chat.Decision{
			choose("refuse", `{"reason":"period_out_of_range"}`),
			choose("get_sales", `{"group_by":["month"],"from":"2010-01-01","to":"2010-12-31"}`),
		}
		for _, decision := range decisions {
			reply := answer(t, &fakeAI{decision: decision}, sales)
			if reply.Outcome != chat.RefusedNoData || reply.Result != nil {
				t.Errorf("%s: %+v", decision.Input, reply)
			}
			if !strings.Contains(reply.Message, "2026-08-31") || !strings.Contains(reply.Message, "2026-11-30") {
				t.Errorf("データの期間がありません: %q", reply.Message)
			}
		}
	})

	t.Run("AI を呼べないときは、そのことを返す", func(t *testing.T) {
		service := chat.NewService(chat.Options{AI: &fakeAI{err: errors.New("timeout")}, Sales: sales})
		if _, err := service.Answer(context.Background(), 1, "質問"); !errors.Is(err, chat.ErrAIUnavailable) {
			t.Errorf("ErrAIUnavailable のはず: %v", err)
		}
	})
}
