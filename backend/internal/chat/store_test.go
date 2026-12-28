package chat_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"storechat/internal/access"
	"storechat/internal/analytics"
	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	"storechat/internal/forecast"
	forecastpg "storechat/internal/forecast/postgres"
)

// 店舗 1 つに絞った集計（docs/adr/0084-verified-questions.md）。データは e2e/fixture.sql に、在庫と客数を足す。

const storeRows = `
	INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES
	  ('2026-11-30', 1, 101, 3, 0, false), ('2026-11-30', 1, 102, 0, 0, true),
	  ('2026-11-30', 2, 101, 0, 0, true), ('2026-11-30', 2, 102, 4, 0, false);
	INSERT INTO store_daily (day_date, store_id, customers) VALUES ('2026-11-30', 1, 3), ('2026-11-30', 2, 4);`

var shibuya = access.Store{ID: 2, Name: "渋谷店"}

// T-711: 売上・売れ筋・在庫・欠品・客単価は、質問で言われた店舗だけの数字になる。店長の画面と同じ絞り方なので、店長に見える数字と一致する。
// 答えの文・計算の条件に、店舗が入る
func TestAnswersForOneStore(t *testing.T) {
	pool := dbtest.WithFixture(t)
	if _, err := pool.Exec(t.Context(), storeRows); err != nil {
		t.Fatal(err)
	}
	sales := analyticspg.NewSales(pool)
	only := access.Limit(t.Context(), shibuya)
	november := date("2026-11-01")
	total := func(query analytics.Query) func() (any, error) {
		return func() (any, error) { return sales.Total(only, query) }
	}
	for _, c := range []struct {
		name, tool, input, message string
		want                       func() (any, error)
	}{
		{"売上", "get_sales", `{"product":"","store":"渋谷店","group_by":["category"],"period":"this_month","compare":"none","from":"","to":""}`, "渋谷店の、カテゴリ別の売上です。",
			total(analytics.Query{GroupBy: guideDimensions(analytics.Category), From: november, To: date("2026-11-30")})},
		{"売上（店舗別）", "get_sales", `{"product":"","store":"渋谷","group_by":["store"],"period":"none","compare":"none","from":"","to":""}`, "渋谷店の売上です。",
			total(analytics.Query{GroupBy: guideDimensions(analytics.Store)})},
		// 何ごとかを言われていなければ（「渋谷店の 11 月の売上は、去年と比べてどう？」）、その店舗の行で答える
		{"売上（切り口がない）", "get_sales", `{"product":"","store":"渋谷店","group_by":[],"period":"this_month","compare":"none","from":"","to":""}`, "渋谷店の売上です。",
			total(analytics.Query{GroupBy: guideDimensions(analytics.Store), From: november, To: date("2026-11-30")})},
		{"売れ筋", "get_ranking", `{"store":"渋谷店","period":"none","n":10,"from":"","to":""}`, "渋谷店の2026年11月の、売れ筋と死に筋の商品です。",
			func() (any, error) { return sales.Rank(only, analytics.RankingQuery{N: 10}) }},
		{"在庫", "get_inventory", `{"report":"turnover","store":"渋谷店","period":"none","month":""}`, "渋谷店の2026年11月の、在庫の回転率と販売率です。",
			func() (any, error) { return sales.Inventory(only, nil) }},
		{"欠品", "get_inventory", `{"report":"stockouts","store":"渋谷店","period":"none","month":"2026-11"}`, "渋谷店の2026年11月の、欠品が多い商品です。",
			func() (any, error) { return sales.Stockouts(only, november) }},
		{"客単価", "get_customers", `{"report":"spend","store":"渋谷店","period":"this_month","month":""}`, "渋谷店の2026年11月の、客数と客単価です。",
			func() (any, error) { return sales.Spend(only, november) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			reply, err := chat.NewService(chat.Options{AI: &fakeAI{decision: choose(c.tool, c.input)}, Sales: sales}).Answer(t.Context(), 1, "渋谷店はどう？")
			if err != nil {
				t.Fatal(err)
			}
			if reply.Outcome != chat.Answered || reply.Message != c.message {
				t.Errorf("%s %q（期待は %q）", reply.Outcome, reply.Message, c.message)
			}
			if reply.Store == nil || *reply.Store != shibuya {
				t.Errorf("絞った店舗: %+v", reply.Store)
			}
			got := reply.Report
			if reply.Result != nil {
				got = *reply.Result
			}
			want, err := c.want()
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("渋谷店の店長に見える数字と違います\n得た: %+v\n期待: %+v", got, want)
			}
			if whole := fmt.Sprintf("%+v", got); strings.Contains(whole, "新宿店") {
				t.Errorf("ほかの店舗の数字があります: %s", whole)
			}
			conditions := chat.ScopedConditionsOf(t.Context(), reply)
			if !slices.Contains(conditions, chat.Condition{Label: "店舗", Value: "渋谷店だけ"}) {
				t.Errorf("計算の条件に、店舗がありません: %+v", conditions)
			}
		})
	}
}

// T-711: 予測・売上が動いた理由・欠品リスクも、質問で言われた店舗だけなら、その店舗を返事に持つ。全店舗の答えと、当たり具合には付かない
func TestOtherAnswersSayTheirStore(t *testing.T) {
	pool := dbtest.WithFixture(t)
	sales, forecasts := analyticspg.NewSales(pool), forecastpg.NewReader(pool)
	for _, c := range []struct {
		name        string
		sales       chat.Sales
		tool, input string
		store       *access.Store
	}{
		{"予測", sales, "get_forecast", `{"product":"牛乳","store":"渋谷店","days":28}`, &shibuya},
		{"予測（全店舗）", sales, "get_forecast", `{"product":"牛乳","store":"","days":28}`, nil},
		{"当たり具合", sales, "get_forecast_accuracy", `{}`, nil},
		{"売上が動いた理由", withChange(t, novemberChange(100, -10, 0)), "get_sales_change", `{"store":"渋谷店","compare":"none","period":"none","month":""}`, &shibuya},
		{"欠品リスク", withRisks(t, someRisks()...), "get_stockout_risk", `{"view":"products","store":"渋谷店"}`, &shibuya},
		{"欠品リスク（全店舗）", withRisks(t, someRisks()...), "get_stockout_risk", `{"view":"products","store":""}`, nil},
		{"売上（全店舗）", sales, "get_sales", `{"product":"","store":"","group_by":["store"],"period":"none","compare":"none","from":"","to":""}`, nil},
	} {
		reply, err := chat.NewService(chat.Options{AI: &fakeAI{decision: choose(c.tool, c.input)}, Sales: c.sales, Forecasts: forecasts}).Answer(t.Context(), 1, "質問")
		if err != nil || reply.Outcome != chat.Answered || !reflect.DeepEqual(reply.Store, c.store) {
			t.Errorf("%s: %s %q 店舗 %+v %v", c.name, reply.Outcome, reply.Message, reply.Store, err)
		}
	}
}

// T-711: 店舗が 1 つに決まらなければ断る。店長がほかの店舗を言えば断る。リピート率は地域ごとなので、店舗では絞らずに断る
func TestStoresThatCannotBeAnswered(t *testing.T) {
	sales := analyticspg.NewSales(dbtest.WithFixture(t))
	headquarters, manager := t.Context(), shinjukuManager(t.Context())
	inputs := map[string]string{
		"get_sales":     `{"product":"","store":"%s","group_by":["month"],"period":"none","compare":"none","from":"","to":""}`,
		"get_ranking":   `{"store":"%s","period":"none","n":10,"from":"","to":""}`,
		"get_inventory": `{"report":"stockouts","store":"%s","period":"none","month":""}`,
		"get_customers": `{"report":"spend","store":"%s","period":"none","month":""}`,
	}
	for tool, input := range inputs {
		for _, c := range []struct {
			name    string
			ctx     context.Context
			store   string
			outcome chat.Outcome
			message string
		}{
			{"ない店舗", headquarters, "池袋店", chat.RefusedNoData, "その名前の店舗は見つかりません。"},
			{"2 つに当てはまる", headquarters, "店", chat.RefusedNoData, "その名前の店舗は見つかりません。"},
			{"店長に、ほかの店舗", manager, "渋谷店", chat.RefusedOutOfScope, "見られるのは、担当の店舗のデータだけです。"},
			{"店長の、担当の店舗", manager, "新宿店", chat.Answered, ""},
			{"空白だけ", headquarters, "　", chat.Answered, ""},
		} {
			reply, err := chat.NewService(chat.Options{AI: &fakeAI{decision: choose(tool, fmt.Sprintf(input, c.store))}, Sales: sales}).Answer(c.ctx, 1, "質問")
			if err != nil {
				t.Fatal(err)
			}
			if reply.Outcome != c.outcome || c.message != "" && reply.Message != c.message || c.outcome != chat.Answered && (reply.Result != nil || reply.Report != nil || reply.Store != nil) {
				t.Errorf("%s %s: %s %q %+v", tool, c.name, reply.Outcome, reply.Message, reply.Store)
			}
		}
	}
	reply, err := chat.NewService(chat.Options{AI: &fakeAI{decision: choose("get_customers", `{"report":"repeat","store":"渋谷店","period":"none","month":""}`)}, Sales: sales}).
		Answer(headquarters, 1, "リピート率は？")
	if err != nil || reply.Outcome != chat.RefusedOutOfScope || reply.Message != namedRefusal || reply.Report != nil {
		t.Errorf("リピート率: %s %q %v", reply.Outcome, reply.Message, err)
	}
}

// T-711（ADR-0021）: 店舗の名指しは、その店舗に絞ったときも満たす。もう 1 つの店舗・地域・カテゴリの名指しは、店舗で絞っても満たさない
func TestAStoreFilterSatisfiesOnlyThatStore(t *testing.T) {
	sales := analyticspg.NewSales(dbtest.WithFixture(t))
	for _, c := range []struct {
		question, tool, input string
		refused               bool
	}{
		{"渋谷店の先月の売れ筋は？", "get_ranking", `{"store":"渋谷店"}`, false},
		{"渋谷の売上は？", "get_sales", `{"store":"渋谷店","group_by":["month"]}`, false},
		{"渋谷店の欠品は？", "get_inventory", `{"report":"stockouts","store":"渋谷店"}`, false},
		{"渋谷店の客単価は？", "get_customers", `{"report":"spend","store":"渋谷店"}`, false},
		{"渋谷店の飲料の売上は？", "get_sales", `{"store":"渋谷店","group_by":["category"]}`, false},
		{"渋谷店の先月の売れ筋は？", "get_ranking", `{"store":""}`, true},
		{"渋谷店の先月の売れ筋は？", "get_ranking", `{"store":"新宿店"}`, true},
		{"新宿店と渋谷店の売上を比べて", "get_sales", `{"store":"渋谷店","group_by":["store"]}`, true},
		{"新宿店と渋谷店の客単価は？", "get_customers", `{"report":"spend","store":"渋谷店"}`, true},
		{"新宿店と渋谷店の在庫の回転率は？", "get_inventory", `{"report":"turnover","store":"渋谷店"}`, true},
		{"渋谷店のリピート率は？", "get_customers", `{"report":"repeat","store":"渋谷店"}`, true},
		{"関東の渋谷店の売上は？", "get_sales", `{"store":"渋谷店","group_by":["month"]}`, true},
		{"渋谷店の飲料の売上は？", "get_sales", `{"store":"渋谷店","group_by":["month"]}`, true},
	} {
		reply, err := chat.NewService(chat.Options{AI: &fakeAI{decision: choose(c.tool, c.input)}, Sales: sales}).Answer(t.Context(), 1, c.question)
		if err != nil {
			t.Fatal(err)
		}
		want := chat.Answered
		if c.refused {
			want = chat.RefusedOutOfScope
		}
		if reply.Outcome != want || c.refused && reply.Message != namedRefusal {
			t.Errorf("「%s」%s %s: %s %q（期待は %s）", c.question, c.tool, c.input, reply.Outcome, reply.Message, want)
		}
	}
}

// T-711: 店舗と商品を一緒に言われた売上も、その店舗だけ。ほかの商品の候補も、その店舗の売上で並び、選ぶと、その店舗で答える
func TestProductSalesForOneStore(t *testing.T) {
	pool := withProducts(t)
	reply := askProduct(t, t.Context(), pool, "渋谷店のミルクの売上は？", `{"product":"ミルク","store":"渋谷店","group_by":[],"period":"none","compare":"none","from":"","to":""}`)
	if reply.Outcome != chat.Answered || reply.Message != "渋谷店のミルクの、月別の売上です。" || reply.Store == nil || *reply.Store != shibuya {
		t.Fatalf("%s %q %+v", reply.Outcome, reply.Message, reply.Store)
	}
	if len(reply.Result.Rows) != 0 { // ミルクは、新宿店でだけ売れている
		t.Errorf("ほかの店舗の売上があります: %+v", reply.Result.Rows)
	}
	if reply.Choices == nil || reply.Choices.AmountLabel != "売上（渋谷店・直近 3 か月）" || !slices.Equal(choiceLabels(reply), []string{"「ミルク」を含む 3 商品の合計", "低脂肪ミルク", "特濃ミルク"}) {
		t.Fatalf("候補: %+v", reply.Choices)
	}
	low := reply.Choices.Items[1]
	if low.SalesAmount != 700 || low.Question != "渋谷店の低脂肪ミルクの売上を、月別に見る（直近 3 か月）" || low.Request.StoreID == nil || *low.Request.StoreID != 2 {
		t.Errorf("低脂肪ミルク: %+v", low)
	}

	service := chat.NewService(chat.Options{AI: &fakeAI{}, Sales: analyticspg.NewSales(pool), Forecasts: forecastpg.NewReader(pool)})
	chosen, err := service.Guide(t.Context(), 1, "", low.Request)
	if err != nil || chosen.Outcome != chat.Answered || chosen.Message != "渋谷店の低脂肪ミルクの、月別の売上です。" || chosen.Store == nil || *chosen.Store != shibuya {
		t.Fatalf("選んだあと: %s %q %+v %v", chosen.Outcome, chosen.Message, chosen.Store, err)
	}
	if rows := chosen.Result.Rows; len(rows) != 1 || rows[0].SalesAmount != 700 {
		t.Errorf("選んだあとの行: %+v", rows)
	}
	if chosen.Choices == nil || chosen.Choices.AmountLabel != "売上（渋谷店・直近 3 か月）" {
		t.Errorf("選んだあとの候補: %+v", chosen.Choices)
	}

	// 店舗は、商品を選んだ売上だけに付けられる。ない店舗と、店長のほかの店舗は断る
	request := low.Request
	request.ProductIDs, request.ProductWord = nil, ""
	if _, err := service.Guide(t.Context(), 1, "", request); !errors.Is(err, chat.ErrInvalidGuide) {
		t.Errorf("商品のない売上に、店舗: %v", err)
	}
	if _, err := service.Guide(shinjukuManager(t.Context()), 1, "", low.Request); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("店長が、ほかの店舗: %v", err)
	}
	missing := 99
	request = low.Request
	request.StoreID = &missing
	if _, err := service.Guide(t.Context(), 1, "", request); !errors.Is(err, chat.ErrGuideNotFound) {
		t.Errorf("ない店舗: %v", err)
	}
}

// T-711: 店舗で絞った答えの A3 のレポートは、同じ店舗で集計し直す。店長が、ほかの店舗の答えを紙にすることはできない
func TestPaperOfAnAnswerForOneStore(t *testing.T) {
	w := newPaperWorld(t, lastYear+storeRows, 100)
	scoped := func(question, result string) {
		t.Helper()
		if _, err := w.pool.Exec(t.Context(), `INSERT INTO question_logs (user_id, asked_at, question, outcome, via, conversation_id, reply)
			VALUES ($1, now(), $2, 'answered', 'chat', $3, $4)`, w.user, question, paperConversation,
			`{"conversation_id":"`+paperConversation+`","outcome":"answered","message":"答えです。","store_scope":{"store_id":2,"store_name":"渋谷店"},"result":`+result+`}`); err != nil {
			t.Fatal(err)
		}
	}
	scoped("渋谷店の売上は？", salesByStore)
	scoped("渋谷店の売れ筋は？", rankingTop)
	scoped("渋谷店の客単価は？", spendInNov)
	scoped("渋谷店の在庫の回転率は？", stockInNov)
	scoped("渋谷店の欠品は？", `{"kind":"stockouts","month":"2026-11","rows":[]}`)
	scoped("渋谷店の牛乳の予測は？", `{"kind":"forecast","product":{"product_id":101,"product_name":"牛乳 1L"},"store":{"store_id":2,"store_name":"渋谷店"},"horizon_days":28}`)
	for n := range 6 {
		paper := w.paper(t, t.Context(), n+1)
		if got := fact(paper, "店舗"); got != "渋谷店だけ" || !strings.Contains(paper.Basis, "店舗：渋谷店だけ") {
			t.Errorf("%s: 店舗 = %q、根拠 = %q", paper.Title, got, paper.Basis)
		}
		if whole := fmt.Sprintf("%+v", paper); strings.Contains(whole, "新宿店") {
			t.Errorf("%s: ほかの店舗の数字があります: %s", paper.Title, whole)
		}
	}
	expectRows(t, "売上の表", w.paper(t, t.Context(), 1).Table, [][]string{{"渋谷店", "4,000"}})

	_, err := w.service.Paper(shinjukuManager(t.Context()), w.user, chat.PaperRequest{Conversation: paperConversation, Answer: 1})
	if !errors.Is(err, chat.ErrInvalidPaper) {
		t.Errorf("新宿店の店長が、渋谷店の答えを紙にした: %v", err)
	}
}

// T-711: 続きの質問にも、絞った店舗が渡る（直前の集計の引数に残る）
func TestTheStoreIsHandedToTheNextQuestion(t *testing.T) {
	r := newRemembering(dbtest.WithFixture(t))
	r.decide("渋谷店の先月の売上を、月別で", choose("get_sales", `{"product":"","store":"渋谷店","group_by":["month"],"period":"last_month","compare":"none","from":"","to":""}`))
	r.decide("カテゴリ別にして", choose("get_sales", `{"same_target":true,"product":"","store":"渋谷店","group_by":["category"],"period":"last_month","compare":"none","from":"","to":""}`))
	reply := r.ask(t, t.Context(), r.user(t), "渋谷店の先月の売上を、月別で", "カテゴリ別にして")
	expectPrevious(t, r.ai.last(t), "渋谷店の先月の売上を、月別で", "get_sales", `{"product":"","store":"渋谷店","group_by":["month"],"period":"last_month","compare":"none","from":"","to":""}`)
	if reply.Outcome != chat.Answered || reply.Message != "渋谷店の、カテゴリ別の売上です。" || reply.Result.Rows[0].SalesAmount != 1200 {
		t.Errorf("%s %q %+v", reply.Outcome, reply.Message, reply.Result)
	}
	if _, isForecast := reply.Report.(forecast.Forecast); isForecast {
		t.Error("売上のはず")
	}
}
