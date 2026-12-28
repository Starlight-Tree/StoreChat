package chat_test

import (
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace/noop"

	"storechat/internal/access"
	"storechat/internal/analytics"
	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	forecastpg "storechat/internal/forecast/postgres"
	"storechat/internal/usage"
	usagepg "storechat/internal/usage/postgres"
)

// 確かめ済みの質問（docs/adr/0084-verified-questions.md）。データは e2e/fixture.sql（最終日 2026-11-30、店舗は新宿店・渋谷店、商品は牛乳 1L と緑茶 500ml）。

// buttonQuestion は、testdata/button-questions.json の 1 行。画面のテスト（T-709）と同じ表を読む。
type buttonQuestion struct {
	Role, Button, Question, Tool string
	Input                        json.RawMessage
}

func buttonQuestions(t *testing.T) []buttonQuestion {
	t.Helper()
	raw, err := os.ReadFile("testdata/button-questions.json")
	if err != nil {
		t.Fatal(err)
	}
	var table []buttonQuestion
	if err := json.Unmarshal(raw, &table); err != nil {
		t.Fatal(err)
	}
	if len(table) == 0 {
		t.Fatal("表が空です")
	}
	return table
}

func shinjukuManager(ctx context.Context) context.Context {
	return access.Limit(ctx, access.Store{ID: 1, Name: "新宿店"})
}

// sameJSON は、2 つの JSON が、同じ中身か。
func sameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	var left, right any
	if err := json.Unmarshal(a, &left); err != nil {
		t.Fatalf("%v: %s", err, a)
	}
	if err := json.Unmarshal(b, &right); err != nil {
		t.Fatalf("%v: %s", err, b)
	}
	return reflect.DeepEqual(left, right)
}

func verifying(t *testing.T, ai chat.AI, sales chat.Sales, forecasts chat.Forecasts) *chat.Service {
	t.Helper()
	return chat.NewService(chat.Options{AI: ai, Sales: sales, Forecasts: forecasts, Verified: chat.VerifiedQuestions()})
}

// T-707: ボタンの質問の全部が、表の道具と引数になり、AI を呼ばずに答える
func TestEveryButtonQuestionIsVerified(t *testing.T) {
	pool := dbtest.WithFixture(t)
	for _, c := range buttonQuestions(t) {
		t.Run(c.Role+" "+c.Button+" "+c.Question, func(t *testing.T) {
			ctx := t.Context()
			if c.Role == "manager" {
				ctx = shinjukuManager(ctx)
			}
			ai := &fakeAI{decision: choose("refuse", `{"reason":"unintelligible"}`)}
			service := verifying(t, ai, analyticspg.NewSales(pool), forecastpg.NewReader(pool))
			decision, ok, err := chat.VerifiedDecision(ctx, service, c.Question)
			if err != nil || !ok {
				t.Fatalf("登録にありません: %v", err)
			}
			if decision.Tool != c.Tool || !sameJSON(t, decision.Input, c.Input) {
				t.Errorf("\n得た: %s %s\n期待: %s %s", decision.Tool, decision.Input, c.Tool, c.Input)
			}
			reply, err := service.Answer(ctx, 1, c.Question)
			if err != nil {
				t.Fatal(err)
			}
			if ai.calls != 0 {
				t.Errorf("AI を %d 回呼びました", ai.calls)
			}
			// 既知のデータには、前年と在庫が無い。数字を出せない断り（no_data）は、集計まで進んだ印
			if reply.Outcome != chat.Answered && reply.Outcome != chat.RefusedNoData {
				t.Errorf("%s %q", reply.Outcome, reply.Message)
			}
		})
	}
}

// T-707: 空白・句読点・全角半角・「見せて」「教えて」の違いは、同じ質問とみなす。月・店舗・商品は、言われたとおりに入る
func TestVerifiedQuestionsIgnoreSmallDifferences(t *testing.T) {
	pool := dbtest.WithFixture(t)
	service := verifying(t, &fakeAI{}, analyticspg.NewSales(pool), forecastpg.NewReader(pool))
	const (
		why       = `{"store":"","compare":"previous_year","period":"none","month":"2026-11"}`
		stores    = `{"product":"","store":"","group_by":["store"],"compare":"previous_year","period":"none","from":"2026-11-01","to":"2026-11-30"}`
		monthly   = `{"product":"","store":"","group_by":["month"],"compare":"none","period":"none","from":"2025-12-01","to":"2026-11-30"}`
		stockouts = `{"report":"stockouts","store":"","period":"none","month":""}`
		milk      = `{"product":"牛乳","store":"","days":28}`
		products  = `{"view":"products","store":""}`
	)
	for _, c := range []struct{ question, tool, input string }{
		// 空白・句読点・全角半角・終わりの言い方
		{"2026年11月の売上が前年の同じ月より減ったのはなぜ", "get_sales_change", why},
		{"２０２６年１１月の売上が、前年の同じ月より減ったのはなぜ？", "get_sales_change", why},
		{"  2026 年 11 月の売上が、 前年の同じ月より減ったのはなぜ? ", "get_sales_change", why},
		{"2026年11月の売上が前年の同じ月より減ったのはなぜ？教えてください。", "get_sales_change", why},
		{"2026年11月の店舗別の売上を前年の同じ月と比べてください", "get_sales", stores},
		{"2026年11月の店舗別の売上を、前年の同じ月と比べて見せて。", "get_sales", stores},
		{"直近12か月の月別の売上を教えて", "get_sales", monthly},
		{"直近 12 か月の、月別の売上は？", "get_sales", monthly},
		{"欠品が多い商品は？", "get_inventory", stockouts},
		{"欠品が多い商品を見せてください", "get_inventory", stockouts},
		{"牛乳のこれから4週間の販売数の予測を教えて", "get_forecast", milk},
		{"欠品リスクが高い商品を教えて", "get_stockout_risk", products},
		// 「増えた」も、なぜを聞く質問。増えたか減ったかは、集計が答える
		{"2026 年 11 月の売上が、前年の同じ月より増えたのはなぜ？", "get_sales_change", why},
		// 前の文と、意味が 1 つに決まる言い換え
		{"牛乳の、これから 4 週間の売上の予測を見せて", "get_forecast", milk},
		{"2026 年 11 月に売上が減ったのはどの店舗？", "get_sales", stores},
		// 月は、文の月。今月・先月は、言い方のまま渡す。言われていなければ、集計の決まりに任せる
		{"2026 年 9 月の売れ筋と死に筋の上位 10 件を教えて", "get_ranking", `{"store":"","period":"none","n":10,"from":"2026-09-01","to":"2026-09-30"}`},
		{"今月の売れ筋と死に筋の上位 10 件は？", "get_ranking", `{"store":"","period":"this_month","n":10,"from":"","to":""}`},
		{"売れ筋と死に筋の上位 10 件", "get_ranking", `{"store":"","period":"none","n":10,"from":"","to":""}`},
		{"先月の売上が、前年の同じ月より減ったのはなぜ？", "get_sales_change", `{"store":"","compare":"previous_year","period":"last_month","month":""}`},
		{"先月に欠品が多い商品を教えて", "get_inventory", `{"report":"stockouts","store":"","period":"last_month","month":""}`},
		// 店舗は、月の前でも後でもよい
		{"渋谷店の 2026 年 10 月の売れ筋と死に筋の上位 10 件を教えて", "get_ranking", `{"store":"渋谷店","period":"none","n":10,"from":"2026-10-01","to":"2026-10-31"}`},
		{"渋谷店の欠品リスクが高い商品は？", "get_stockout_risk", `{"view":"products","store":"渋谷店"}`},
		// 商品は、名前の一部でも、ちょうどの名前でもよい。空白の違いは、DB の名前に直す
		{"渋谷店の牛乳の、これから 4 週間の販売数の予測を見せて", "get_forecast", `{"product":"牛乳","store":"渋谷店","days":28}`},
		{"牛乳1Lの、これから 4 週間の販売数の予測を見せて", "get_forecast", `{"product":"牛乳 1L","store":"","days":28}`},
	} {
		decision, ok, err := chat.VerifiedDecision(t.Context(), service, c.question)
		if err != nil {
			t.Fatal(err)
		}
		if !ok {
			t.Errorf("「%s」は、登録した質問のはず", c.question)
			continue
		}
		if decision.Tool != c.tool || !sameJSON(t, decision.Input, []byte(c.input)) {
			t.Errorf("「%s」\n得た: %s %s\n期待: %s %s", c.question, decision.Tool, decision.Input, c.tool, c.input)
		}
	}
}

// T-708: 期間・店舗・比べ方・商品を足した文と、意味の違う文は、登録した質問とみなさず、AI に読ませる
func TestOtherQuestionsAreNotVerified(t *testing.T) {
	pool := dbtest.WithFixture(t)
	ai := &fakeAI{decision: choose("refuse", `{"reason":"unintelligible"}`)}
	service := verifying(t, ai, analyticspg.NewSales(pool), forecastpg.NewReader(pool))
	for _, question := range []string{
		// 期間を足した
		"先月の、月別の店舗売上を見せて",
		"2026 年 11 月の、欠品リスクが高い商品は？",
		"来月の、牛乳の、これから 4 週間の販売数の予測を見せて",
		"直近 4 週の売れ筋と死に筋の上位 10 件を教えて",
		"2026 年 13 月の売れ筋と死に筋の上位 10 件を教えて",
		"2026 年 10 月と 2026 年 11 月に欠品が多い商品を教えて",
		// 店舗を足した
		"渋谷店の、月別の店舗売上を見せて",
		"渋谷店の、2026 年 11 月の店舗別の売上を、前年の同じ月と比べて",
		"2026 年 11 月の渋谷店のリピート客の割合は、地域ごとにどう違う？",
		"渋谷店と新宿店の売れ筋と死に筋の上位 10 件を教えて",
		"池袋店の売れ筋と死に筋の上位 10 件を教えて",
		"関東の売れ筋と死に筋の上位 10 件を教えて",
		// 比べ方を足したか、替えた
		"月別の店舗売上を、前年の同じ月と比べて",
		"2026 年 11 月の店舗別の売上を、先月と比べて",
		"2026 年 11 月の売上が、予算より減ったのはなぜ？",
		"先月の時間帯別の売上は、先月と比べてどう？",
		// 商品を足した
		"2026 年 11 月の牛乳の売上が、前年の同じ月より減ったのはなぜ？",
		"牛乳の店舗別の売上を、前年の同じ月と比べて",
		"牛乳が欠品が多い商品を教えて",
		// 意味の違う文
		"2026 年 11 月の売上は、前年の同じ月より減った？",
		"2026 年 11 月の売上が、前年の同じ月より減ったのはいつ？",
		"2026 年 11 月の売上を、前年の同じ月と比べて",
		"売上が増えたのはどの店舗？",
		// 会話の途中なら、前の話（渋谷店の売上など）の続きにも読める
		"売上が減ったのはなぜ？", "売上が減ったのはどのカテゴリ？", "売上が減ったのはどの時間帯？",
		"直近 12 か月の売上を見せて",
		"月別の売上を見せて",
		"欠品が少ない商品を教えて",
		"欠品リスクが低い商品は？",
		"売れ筋と死に筋の上位 5 件を教えて",
		"売れ筋を教えて",
		// 商品の所に、商品でない言葉が入っている
		"渋谷店の、これから 4 週間の売上の予測を見せて",
		"全店舗の、これから 4 週間の売上の予測を見せて",
		"紅茶の、これから 4 週間の販売数の予測を見せて",
		"牛乳と緑茶の、これから 4 週間の販売数の予測を見せて",
		"これから 4 週間の売上の予測を見せて",
		// 文が終わっていない
		"見せて", "ください", "？", "2026 年 11 月", "渋谷店",
	} {
		if decision, ok, err := chat.VerifiedDecision(t.Context(), service, question); err != nil || ok {
			t.Errorf("「%s」は、登録した質問ではないはず: %s %s %v", question, decision.Tool, decision.Input, err)
		}
		calls := ai.calls
		if _, err := service.Answer(t.Context(), 1, question); err != nil || ai.calls != calls+1 {
			t.Errorf("「%s」は、AI に読ませるはず: %d 回 %v", question, ai.calls-calls, err)
		}
	}
}

// T-707: 登録を渡さなければ、照合しない。店長がほかの店舗を言ったら、照合の前に断る
func TestVerifyingIsOptionalAndComesAfterTheRoleCheck(t *testing.T) {
	pool := dbtest.WithFixture(t)
	ai := &fakeAI{decision: choose("get_sales", `{"group_by":["month","store"]}`)}
	if _, err := chat.NewService(chat.Options{AI: ai, Sales: analyticspg.NewSales(pool)}).Answer(t.Context(), 1, "月別の店舗売上を見せて"); err != nil || ai.calls != 1 {
		t.Errorf("登録が無ければ、AI に読ませるはず: %d 回 %v", ai.calls, err)
	}
	reply, err := verifying(t, ai, analyticspg.NewSales(pool), nil).Answer(shinjukuManager(t.Context()), 1, "2026 年 11 月の渋谷店の売れ筋と死に筋の上位 10 件を教えて")
	if err != nil || reply.Outcome != chat.RefusedOutOfScope || reply.Message != "見られるのは、担当の店舗のデータだけです。" || ai.calls != 1 {
		t.Errorf("%s %q AI %d 回 %v", reply.Outcome, reply.Message, ai.calls, err)
	}
}

// T-707: AI の費用は 0 円で、質問の回数には数える。T-708: 会話の途中でも、前の名指しを引き継がない。登録した答えの続きの質問には、その集計が渡る
func TestVerifiedQuestionsInAConversation(t *testing.T) {
	r := newRemembering(dbtest.WithFixture(t))
	r.service = chat.NewService(chat.Options{AI: r.ai, Sales: analyticspg.NewSales(r.pool), Forecasts: forecastpg.NewReader(r.pool),
		Usage: r.ledger, Memory: r.ledger, Verified: chat.VerifiedQuestions()})
	r.decide("渋谷店の先月の売上を、店舗別で", choose("get_sales", `{"group_by":["store"],"period":"last_month"}`))
	r.decide("渋谷店の先月の売上は？", choose("ask_clarification", `{"topic":"dimension","period":"last_month"}`))
	r.decide("先月は？", choose("get_ranking", `{"period":"last_month","n":10,"from":"","to":""}`))

	const ranking = "2026 年 11 月の売れ筋と死に筋の上位 10 件を教えて"
	for _, before := range []string{"渋谷店の先月の売上を、店舗別で", "渋谷店の先月の売上は？"} {
		user := r.user(t)
		reply := r.ask(t, t.Context(), user, before, ranking)
		if got, ok := reply.Report.(analytics.Ranking); reply.Outcome != chat.Answered || !ok || got.Top[0].SalesAmount != 2400 || reply.Store != nil {
			t.Errorf("「%s」のあと: 全店舗の売れ筋のはず: %s %q %+v", before, reply.Outcome, reply.Message, reply.Report)
		}
		if len(r.ai.got) == 0 || r.ai.last(t) != nil {
			t.Errorf("AI を呼ぶのは、前の質問の 1 回だけのはず")
		}
	}

	user := r.user(t)
	calls := len(r.ai.got)
	r.ask(t, t.Context(), user, ranking, "先月は？")
	if len(r.ai.got) != calls+1 {
		t.Errorf("AI を呼ぶのは、続きの質問の 1 回だけのはず: %d 回", len(r.ai.got)-calls)
	}
	expectPrevious(t, r.ai.last(t), ranking, "get_ranking", `{"store":"","period":"none","n":10,"from":"2026-11-01","to":"2026-11-30"}`)

	// 上限が 2 回の人は、登録した質問でも、3 回目を断られる。費用とトークンは 0
	limited := r.user(t)
	service := chat.NewService(chat.Options{AI: &fakeAI{}, Sales: analyticspg.NewSales(r.pool),
		Usage: usagepg.NewLedger(r.pool, usage.Limits{QuestionsPerDay: 2, YenPerDay: 1000}, time.Now), Verified: chat.VerifiedQuestions()})
	for n, want := range []chat.Outcome{chat.Answered, chat.Answered, chat.RefusedLimit} {
		if reply, err := service.Answer(t.Context(), limited, ranking); err != nil || reply.Outcome != want {
			t.Errorf("%d 回目: %s %v（期待は %s）", n+1, reply.Outcome, err, want)
		}
	}
	var asked, tokens int
	var cost float64
	if err := r.pool.QueryRow(t.Context(), `SELECT count(*), coalesce(sum(tokens), 0)::int, coalesce(sum(cost_yen), 0)::float8
		FROM question_logs WHERE user_id = $1 AND outcome = 'answered'`, limited).Scan(&asked, &tokens, &cost); err != nil {
		t.Fatal(err)
	}
	if asked != 2 || tokens != 0 || cost != 0 {
		t.Errorf("記録: %d 件・%d トークン・%v 円（2 件・0・0 のはず）", asked, tokens, cost)
	}
}

// T-707: 流れの記録（トレース）から、AI を呼んでいないことが分かる
func TestVerifiedQuestionsAreMarkedInTheTrace(t *testing.T) {
	exporter := tracetest.NewInMemoryExporter()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter)))
	t.Cleanup(func() { otel.SetTracerProvider(noop.NewTracerProvider()) })
	service := verifying(t, &fakeAI{}, analyticspg.NewSales(dbtest.WithFixture(t)), nil)
	if _, err := service.Answer(t.Context(), 1, "月別の店舗売上を見せて"); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, span := range exporter.GetSpans() {
		if span.Name == "chat.choose" {
			t.Error("AI を呼んだ部分が残っています")
		}
		if span.Name == "chat.answer" {
			got := attributes(span)
			found = got["storechat.verified"].AsBool() && got["storechat.tool"].AsString() == "get_sales"
		}
	}
	if !found {
		t.Error("確かめ済みの質問で決めた印がありません")
	}
}

// T-717: AI への指示に、登録した質問と、道具と引数の組が、見本として入る。月は、データの最後の月
func TestInstructionsShowTheVerifiedQuestions(t *testing.T) {
	day := func(value string) time.Time { return *date(value) }
	text := chat.Instructions(chat.DataPeriod{First: day("2023-12-01"), Last: day("2026-11-30")})
	for _, want := range []string{
		`「2026 年 11 月の店舗別の売上を、前年の同じ月と比べて」 → get_sales {"product":"","store":"","group_by":["store"],"period":"none","compare":"previous_year","from":"2026-11-01","to":"2026-11-30"}`,
		`「直近 12 か月の、月別の売上を見せて」 → get_sales {"product":"","store":"","group_by":["month"],"period":"none","compare":"none","from":"2025-12-01","to":"2026-11-30"}`,
		`「2026 年 11 月の渋谷店の売れ筋と死に筋の上位 10 件を教えて」 → get_ranking {"store":"渋谷店","period":"none","n":10,"from":"2026-11-01","to":"2026-11-30"}`,
		`「牛乳の、これから 4 週間の販売数の予測を見せて」 → get_forecast {"product":"牛乳","store":"","days":28}`,
		`「欠品リスクが高いのはなぜ？」 → get_stockout_risk {"view":"reasons","store":""}`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("見本がありません: %s", want)
		}
	}
	if count := strings.Count(text, "」 → get_"); count < 8 || count > 10 {
		t.Errorf("見本は 9 行前後のはず: %d 行", count)
	}
	if january := chat.Instructions(chat.DataPeriod{First: day("2023-12-01"), Last: day("2027-01-31")}); !strings.Contains(january, `「2027 年 1 月の店舗別の売上を、`) || strings.Contains(january, "2026 年 11 月の") {
		t.Error("見本の月が、データの最後の月になっていません")
	}
	if !strings.Contains(text, "いちばん減った店舗は？") {
		t.Error("「いちばん減ったのは？」を、比べた売上で答えることが、書いてありません")
	}
	if !strings.Contains(text, "どのくらい減った？") || !strings.Contains(text, "差の額と率") {
		t.Error("比べた売上なら、差の額と率も答えられることが、書いてありません")
	}
	// 年を言われていない月は、データの最後の日までの、いちばん新しいその月。年は AI に数えさせず、アプリが書く
	if !strings.Contains(text, "1 月 = 2026-01、") || !strings.Contains(text, "、11 月 = 2026-11、12 月 = 2025-12") {
		t.Error("年を言われていない月（「11 月」）を、どの年と読むかが、書いてありません")
	}
	if !strings.Contains(text, "「売上の予測」") || !strings.Contains(text, "販売数の予測で答えます") {
		t.Error("売上の予測を聞かれたら、販売数の予測で答えることが、書いてありません")
	}
}

// T-717: 質問の評価の言い換え（evals/cases.json の V-）は、登録した質問ではない（AI が読む）
func TestParaphrasesInTheEvalsAreReadByTheAI(t *testing.T) {
	raw, err := os.ReadFile("../../../evals/cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ ID, Question string }
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	service := verifying(t, &fakeAI{}, analyticspg.NewSales(dbtest.WithFixture(t)), nil)
	count := 0
	for _, c := range cases {
		if !strings.HasPrefix(c.ID, "V-") {
			continue
		}
		count++
		if decision, ok, err := chat.VerifiedDecision(t.Context(), service, c.Question); err != nil || ok {
			t.Errorf("%s「%s」は、登録した質問と同じです: %s %v", c.ID, c.Question, decision.Input, err)
		}
	}
	if count < 8 {
		t.Errorf("言い換えが %d 問しかありません", count)
	}
}

// T-707: 比べる相手を言わない文（「売上が減ったのはどの店舗？」）は、本人が選んだ比べ方で比べ、使ったことを答えに付ける（docs/adr/0077-remembered-answers.md）。
// 選んでいなければ、前年の同じ月。相手を言った文は、設定にかかわらず、そのまま
func TestVerifiedQuestionsFollowTheDefaultComparison(t *testing.T) {
	r := newRemembering(dbtest.WithFixture(t))
	r.service = chat.NewService(chat.Options{AI: r.ai, Sales: analyticspg.NewSales(r.pool), Forecasts: forecastpg.NewReader(r.pool),
		Usage: r.ledger, Memory: r.ledger, Preferences: r.saved, Verified: chat.VerifiedQuestions()})
	chosen, plain := r.user(t), r.user(t)
	if err := r.saved.SetCompare(t.Context(), chosen, analytics.PreviousMonth); err != nil {
		t.Fatal(err)
	}
	const used = "使った: ひと月の売上は、前の月と比べる"
	for _, c := range []struct {
		user        int
		question    string
		compare     analytics.Comparison
		preferences []string
	}{
		{chosen, "2026 年 11 月に売上が減ったのはどの店舗？", analytics.PreviousMonth, []string{used}},
		{chosen, "今月、売上が減ったのはどの店舗？", analytics.PreviousMonth, []string{used}},
		{chosen, "2026 年 11 月の店舗別の売上を、前年の同じ月と比べて", analytics.PreviousYear, nil},
		{plain, "2026 年 11 月に売上が減ったのはどの店舗？", analytics.PreviousYear, nil},
		// 期間を言わなければ、設定は使えない（ひと月の売上のときだけ）ので、前年と比べる
		{chosen, "売上が減ったのはどの店舗？", analytics.PreviousYear, nil},
	} {
		reply := r.ask(t, t.Context(), c.user, c.question)
		expectReply(t, c.question, reply, chat.Answered, c.preferences...)
		if reply.Result != nil && reply.Result.Compare != c.compare {
			t.Errorf("%s: 比べ方 %q（期待は %q）", c.question, reply.Result.Compare, c.compare)
		}
	}
	if len(r.ai.got) != 0 {
		t.Errorf("AI を %d 回呼びました", len(r.ai.got))
	}
}
