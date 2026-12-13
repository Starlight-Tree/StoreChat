package chat_test

import (
	"context"
	"testing"

	"storechat/internal/access"
	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	forecastpg "storechat/internal/forecast/postgres"
)

const namedRefusal = "店舗・地域・カテゴリを 1 つに絞った集計は、まだできません。「先月の店舗別の売上」のように、並べて見る聞き方なら答えられます。"

// T-144（#41、ADR-0021）。データは e2e/fixture.sql（店舗は新宿店・渋谷店、地域は関東、カテゴリは飲料）。
// 名指しした店舗・地域・カテゴリで絞れない集計は、答えずに断る。絞れる集計と、名指しのない質問は答える
func TestNamedButUnfilteredIsRefused(t *testing.T) {
	pool := dbtest.WithFixture(t)
	headquarters := context.Background()
	manager := access.Limit(headquarters, access.Store{ID: 1, Name: "新宿店"})

	for _, c := range []struct {
		who      string
		ctx      context.Context
		question string
		tool     string
		input    string
		refused  bool
	}{
		// 店舗の名指し
		{"本部", headquarters, "渋谷店の先月の売れ筋は？", "get_ranking", `{}`, true},
		{"本部", headquarters, "渋谷店の売上は？", "get_sales", `{"group_by":["month"]}`, true},
		{"本部", headquarters, "渋谷店の売上は？", "get_sales", `{"group_by":["store"]}`, false},
		{"本部", headquarters, "新宿店と渋谷店の売上を比べて", "get_sales", `{"group_by":["month","store"]}`, false},
		{"本部", headquarters, "渋谷の客単価は？", "get_customers", `{"report":"spend"}`, false},
		{"本部", headquarters, "渋谷店のリピート率は？", "get_customers", `{"report":"repeat"}`, true},
		{"本部", headquarters, "渋谷店の在庫の回転率は？", "get_inventory", `{"report":"turnover"}`, false},
		{"本部", headquarters, "渋谷店の欠品は？", "get_inventory", `{"report":"stockouts"}`, true},
		{"本部", headquarters, "渋谷店の牛乳の予測は？", "get_forecast", `{"product":"牛乳","store":"渋谷店"}`, false},
		{"本部", headquarters, "渋谷店の牛乳の予測は？", "get_forecast", `{"product":"牛乳"}`, true},
		{"本部", headquarters, "渋谷店の予測の当たり具合は？", "get_forecast_accuracy", `{}`, true},
		// 地域の名指し
		{"本部", headquarters, "関東の売上は？", "get_sales", `{"group_by":["region"]}`, false},
		{"本部", headquarters, "関東の売上は？", "get_sales", `{"group_by":["store"]}`, true},
		{"本部", headquarters, "関東のリピート率は？", "get_customers", `{"report":"repeat"}`, false},
		{"本部", headquarters, "関東の客単価は？", "get_customers", `{"report":"spend"}`, true},
		// カテゴリの名指し
		{"本部", headquarters, "飲料の売上は？", "get_sales", `{"group_by":["category"]}`, false},
		{"本部", headquarters, "飲料の売上は？", "get_sales", `{"group_by":["product"]}`, true},
		{"本部", headquarters, "飲料の欠品は？", "get_inventory", `{"report":"stockouts"}`, true},
		// 名指しがない
		{"本部", headquarters, "先月の売れ筋は？", "get_ranking", `{}`, false},
		{"本部", headquarters, "店舗ごとの欠品は？", "get_inventory", `{"report":"stockouts"}`, false},
		// 店長: 担当の店舗の名指しは、どの集計でも答える。地域とカテゴリは、本部と同じ
		{"店長", manager, "新宿店の先月の売れ筋は？", "get_ranking", `{}`, false},
		{"店長", manager, "新宿の欠品は？", "get_inventory", `{"report":"stockouts"}`, false},
		{"店長", manager, "関東の売れ筋は？", "get_ranking", `{}`, true},
		{"店長", manager, "飲料の売上は？", "get_sales", `{"group_by":["month"]}`, true},
	} {
		sales := analyticspg.NewSales(pool)
		ai := &fakeAI{decision: choose(c.tool, c.input)}
		service := chat.NewService(chat.Options{AI: ai, Sales: sales, Forecasts: forecastpg.NewReader(pool)})
		reply, err := service.Answer(c.ctx, 1, c.question)
		if err != nil {
			t.Fatalf("%s「%s」%s %s: %v", c.who, c.question, c.tool, c.input, err)
		}
		if c.refused {
			if reply.Outcome != chat.RefusedOutOfScope || reply.Message != namedRefusal || reply.Report != nil || reply.Result != nil {
				t.Errorf("%s「%s」%s %s は断るはず: %s %q", c.who, c.question, c.tool, c.input, reply.Outcome, reply.Message)
			}
			continue
		}
		if reply.Outcome != chat.Answered {
			t.Errorf("%s「%s」%s %s は答えるはず: %s %q", c.who, c.question, c.tool, c.input, reply.Outcome, reply.Message)
		}
	}
}
