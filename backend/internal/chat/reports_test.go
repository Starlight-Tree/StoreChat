package chat_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"storechat/internal/analytics"

	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
)

// T-98。データの最終日は 2026-11-30。
func TestChosenReportsReturnTheAggregationAsItIs(t *testing.T) {
	sales := analyticspg.NewSales(dbtest.WithFixture(t))
	ctx := context.Background()

	ask := func(t *testing.T, tool, input string) chat.Reply {
		t.Helper()
		return answer(t, &fakeAI{decision: choose(tool, input)}, sales)
	}
	expectReport := func(t *testing.T, reply chat.Reply, want any, err error, message string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if reply.Outcome != chat.Answered || !reflect.DeepEqual(reply.Report, want) {
			t.Errorf("結果が集計と違います\n得た: %+v\n期待: %+v", reply, want)
		}
		if reply.Message != message {
			t.Errorf("返答文: %q（期待は %q）", reply.Message, message)
		}
	}
	october := time.Date(2026, time.October, 1, 0, 0, 0, 0, time.UTC)

	t.Run("ランキング", func(t *testing.T) {
		want, err := sales.Rank(ctx, analytics.RankingQuery{N: 1})
		expectReport(t, ask(t, "get_ranking", `{"n":1}`), want, err, "2026年11月の、売れ筋と死に筋の商品です。")
	})
	t.Run("先月の在庫回転率", func(t *testing.T) {
		want, err := sales.Inventory(ctx, &october)
		expectReport(t, ask(t, "get_inventory", `{"report":"turnover","month":"last_month"}`), want, err, "2026年10月の、店舗別の在庫の回転率と販売率です。")
	})
	t.Run("欠品", func(t *testing.T) {
		want, err := sales.Stockouts(ctx, nil)
		expectReport(t, ask(t, "get_inventory", `{"report":"stockouts"}`), want, err, "2026年11月の、欠品が多い商品です。")
	})
	t.Run("客単価（月を指定）", func(t *testing.T) {
		want, err := sales.Spend(ctx, &october)
		expectReport(t, ask(t, "get_customers", `{"report":"spend","month":"2026-10"}`), want, err, "2026年10月の、店舗別の客数と客単価です。")
	})
	t.Run("リピート率", func(t *testing.T) {
		want, err := sales.Repeat(ctx, nil)
		expectReport(t, ask(t, "get_customers", `{"report":"repeat"}`), want, err, "2026年11月の、地域別のリピート率です。")
	})

	t.Run("今月と先月の比較", func(t *testing.T) {
		reply := ask(t, "get_sales", `{"group_by":["store"],"period":"this_month","compare":"previous_month"}`)
		want, err := sales.Total(ctx, analytics.Query{GroupBy: byStore, From: date("2026-11-01"), To: date("2026-11-30"), Compare: analytics.PreviousMonth})
		if err != nil {
			t.Fatal(err)
		}
		if reply.Result == nil || !reflect.DeepEqual(*reply.Result, want) || reply.Message != "いちばん増えたのは、渋谷店（+600 円、+50.0%）です。店舗別の売上と、前月比です。" {
			t.Errorf("%+v", reply)
		}
	})
	t.Run("直近 4 週", func(t *testing.T) {
		reply := ask(t, "get_sales", `{"group_by":["store"],"period":"last_4_weeks"}`)
		if reply.Result == nil || reply.Result.From.Format(time.DateOnly) != "2026-11-03" {
			t.Errorf("%+v", reply)
		}
	})

	t.Run("一覧にない指定は実行せずに断る", func(t *testing.T) {
		cases := [][2]string{
			{"get_sales", `{"group_by":["store"],"period":"next_month"}`},
			{"get_sales", `{"group_by":["store"],"period":"this_month","from":"2026-09-01","to":"2026-09-30"}`},
			{"get_sales", `{"group_by":["store"],"compare":"previous_week"}`},
			{"get_ranking", `{"n":0}`},
			{"get_ranking", `{"n":51}`},
			{"get_inventory", `{"report":"users"}`},
			{"get_inventory", `{"report":"turnover","month":"2026-13"}`},
			{"get_customers", `{"report":"spend","where":"1=1"}`},
		}
		for _, c := range cases {
			if reply := ask(t, c[0], c[1]); reply.Outcome != chat.RefusedOutOfScope || reply.Report != nil || reply.Result != nil {
				t.Errorf("%s %s: %+v", c[0], c[1], reply)
			}
		}
	})
	t.Run("データの外の月は、期間を伝えて断る", func(t *testing.T) {
		for _, c := range [][2]string{
			{"get_inventory", `{"report":"turnover","month":"2010-01"}`},
			{"get_customers", `{"report":"repeat","month":"2027-01"}`},
			{"get_ranking", `{"from":"2010-01-01","to":"2010-01-31"}`},
		} {
			if reply := ask(t, c[0], c[1]); reply.Outcome != chat.RefusedNoData || reply.Report != nil {
				t.Errorf("%s %s: %+v", c[0], c[1], reply)
			}
		}
	})
}

var byStore = []analytics.Dimension{analytics.Store}

func date(value string) *time.Time {
	parsed, err := time.Parse(time.DateOnly, value)
	if err != nil {
		panic(err)
	}
	return &parsed
}
