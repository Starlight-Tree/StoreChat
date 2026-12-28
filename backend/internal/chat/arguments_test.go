package chat_test

import (
	"context"
	"testing"

	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
)

// T-103: 引数は全部必須なので、指定がないものは none か空文字で届く。指定がないものとして実行する
func TestUnspecifiedArgumentsAreIgnored(t *testing.T) {
	sales := analyticspg.NewSales(dbtest.WithFixture(t))
	answer := func(tool, input string) chat.Reply {
		t.Helper()
		service := chat.NewService(chat.Options{AI: &fakeAI{decision: choose(tool, input)}, Sales: sales})
		reply, err := service.Answer(context.Background(), 1, "質問")
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}

	cases := []struct{ name, tool, input, message string }{
		{"期間も比較もない売上", "get_sales",
			`{"group_by":["store"],"period":"none","compare":"none","from":"","to":""}`, "店舗別の売上です。"},
		{"先月との比較", "get_sales",
			`{"group_by":["store"],"period":"this_month","compare":"previous_month","from":"","to":""}`, "いちばん増えたのは、渋谷店（+600 円、+50.0%）です。店舗別の売上と、前月比です。"},
		{"先月のランキング", "get_ranking",
			`{"period":"last_month","n":10,"from":"","to":""}`, "2026年10月の、売れ筋と死に筋の商品です。"},
		{"先月の在庫", "get_inventory",
			`{"report":"turnover","period":"last_month","month":""}`, "2026年10月の、店舗別の在庫の回転率と販売率です。"},
		{"月の指定がない客単価", "get_customers",
			`{"report":"spend","period":"none","month":""}`, "2026年11月の、店舗別の客数と客単価です。"},
		{"数字で言われた月", "get_customers",
			`{"report":"spend","period":"none","month":"2026-09"}`, "2026年9月の、店舗別の客数と客単価です。"},
		{"言い方と同じ期間の日付が付いていても実行する", "get_sales",
			`{"group_by":["store"],"period":"this_month","to":"2026-11-30"}`, "店舗別の売上です。"},
	}
	for _, c := range cases {
		if reply := answer(c.tool, c.input); reply.Outcome != chat.Answered || reply.Message != c.message {
			t.Errorf("%s: %s %q（期待は %q）", c.name, reply.Outcome, reply.Message, c.message)
		}
	}

	refused := answer("get_customers", `{"report":"spend","period":"last_month","month":"2026-09"}`)
	if refused.Outcome != chat.RefusedOutOfScope {
		t.Errorf("言い方と違う月が付いていたら断るはず: %+v", refused)
	}
}
