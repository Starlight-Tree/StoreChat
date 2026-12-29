package chat_test

import (
	"context"
	"slices"
	"testing"

	"storechat/internal/access"
	"storechat/internal/analytics"
	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	forecastpg "storechat/internal/forecast/postgres"
)

const namedRefusal = "この聞き方では、名前を挙げた店舗・地域・カテゴリだけの数字を出せません。「先月の店舗別の売上」のように、並べて見る聞き方なら答えられます。"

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

const droppedRefusal = "商品を絞った売上は、1 つの商品の名前で聞いてください。例えば「牛乳の売上は？」のように聞けます。"

// 分け方が 2 つ以上のときだけ、結果が多すぎると返す
type narrowSales struct{ *analyticspg.Sales }

func (n narrowSales) Total(ctx context.Context, query analytics.Query) (analytics.Result, error) {
	if len(query.GroupBy) > 1 {
		return tooManyRowsSales{n.Sales}.Total(ctx, query)
	}
	return n.Sales.Total(ctx, query)
}

// T-623（ADR-0021）: 聞き返しに答えても、前の質問の名指しを忘れない。絞れない集計は、全体の数字を出さずに断る。
// 言い直した相手は、今の質問だけを見る
func TestNamesAreKeptWhileAnsweringAClarification(t *testing.T) {
	r := newRemembering(withProducts(t))
	r.service = chat.NewService(chat.Options{AI: r.ai, Sales: narrowSales{analyticspg.NewSales(r.pool)}, Forecasts: forecastpg.NewReader(r.pool),
		Usage: r.ledger, Memory: r.ledger})
	again := choose("ask_clarification", `{"topic":"dimension","period":"last_month","from":"","to":""}`)
	for _, question := range []string{"渋谷店の先月の売上は？", "新宿店の先月の売上は？", "関東の先月の売上は？", "飲料の先月の売上は？", "有塩バターの先月の様子は？", "おまかせで"} {
		r.decide(question, again)
	}
	r.decide("渋谷店の予測を見せて", choose("get_forecast", `{"product":"","store":"渋谷店","days":28}`))
	r.decide("渋谷店の店舗別・商品別の売上は？", choose("get_sales", `{"group_by":["store","product"]}`))

	headquarters := t.Context()
	manager := access.Limit(headquarters, access.Store{ID: 1, Name: "新宿店"})
	for _, c := range []struct {
		ctx     context.Context
		earlier []string // 聞き返しになる質問
		answer  string
		tool    string
		input   string
		refusal string // 空なら答える
	}{
		// 店舗
		{headquarters, []string{"渋谷店の先月の売上は？"}, "カテゴリ別で", "get_sales", `{"group_by":["category"],"period":"last_month"}`, namedRefusal},
		{headquarters, []string{"渋谷店の先月の売上は？"}, "売れ筋で", "get_ranking", `{}`, namedRefusal},
		{headquarters, []string{"渋谷店の先月の売上は？", "おまかせで"}, "カテゴリ別で", "get_sales", `{"group_by":["category"],"period":"last_month"}`, namedRefusal},
		{headquarters, []string{"渋谷店の店舗別・商品別の売上は？"}, "商品別だけで", "get_sales", `{"group_by":["product"]}`, namedRefusal},
		{headquarters, []string{"渋谷店の予測を見せて"}, "牛乳 1L で", "get_forecast", `{"product":"牛乳 1L"}`, namedRefusal},
		{headquarters, []string{"渋谷店の先月の売上は？"}, "店舗別で", "get_sales", `{"group_by":["store"],"period":"last_month"}`, ""},
		{headquarters, []string{"渋谷店の予測を見せて"}, "牛乳 1L で", "get_forecast", `{"product":"牛乳 1L","store":"渋谷店"}`, ""},
		// 地域とカテゴリ
		{headquarters, []string{"関東の先月の売上は？"}, "店舗別で", "get_sales", `{"group_by":["store"],"period":"last_month"}`, namedRefusal},
		{headquarters, []string{"関東の先月の売上は？"}, "地域別で", "get_sales", `{"group_by":["region"],"period":"last_month"}`, ""},
		{headquarters, []string{"飲料の先月の売上は？"}, "店舗別で", "get_sales", `{"group_by":["store"],"period":"last_month"}`, namedRefusal},
		// 商品
		{headquarters, []string{"有塩バターの先月の様子は？"}, "店舗別で", "get_sales", `{"group_by":["store"],"period":"last_month"}`, droppedRefusal},
		{headquarters, []string{"有塩バターの先月の様子は？"}, "店舗別で", "get_sales", `{"product":"有塩バター","group_by":["store"],"period":"last_month"}`, ""},
		// 言い直した相手
		{headquarters, []string{"渋谷店の先月の売上は？"}, "全店舗のカテゴリ別で", "get_sales", `{"group_by":["category"],"period":"last_month"}`, ""},
		{headquarters, []string{"渋谷店の予測を見せて"}, "新宿店の牛乳 1L で", "get_forecast", `{"product":"牛乳 1L","store":"新宿店"}`, ""},
		{headquarters, []string{"有塩バターの先月の様子は？"}, "りんごの店舗別で", "get_sales", `{"product":"りんご","group_by":["store"],"period":"last_month"}`, ""},
		{headquarters, []string{"有塩バターの先月の様子は？"}, "ヨーグルトの店舗別で", "get_sales", `{"product":"ヨーグルト","group_by":["store"],"period":"last_month"}`, ""},
		// 店長の担当の店舗は、どの集計でも満たす
		{manager, []string{"新宿店の先月の売上は？"}, "カテゴリ別で", "get_sales", `{"group_by":["category"],"period":"last_month"}`, ""},
	} {
		r.decide(c.answer, choose(c.tool, c.input))
		user := r.user(t)
		if reply := r.ask(t, c.ctx, user, c.earlier...); reply.Outcome != chat.Clarify {
			t.Fatalf("%q は聞き返すはず: %s %q", c.earlier, reply.Outcome, reply.Message)
		}
		reply := r.ask(t, c.ctx, user, append(c.earlier, c.answer)...)
		want := chat.Answered
		if c.refusal != "" {
			want = chat.RefusedOutOfScope
		}
		if reply.Outcome != want || c.refusal != "" && (reply.Message != c.refusal || reply.Result != nil || reply.Report != nil) {
			t.Errorf("%q →「%s」%s %s: %s %q（期待は %s %q）", c.earlier, c.answer, c.tool, c.input, reply.Outcome, reply.Message, want, c.refusal)
		}
	}
}

// T-625（ADR-0021、ADR-0027）: 答えのあとの続きの質問でも、前の質問の名指しを忘れない。続きかどうかは AI が same_target で答え、
// どの相手で、断るかどうかは、アプリが決める。別の話題と、言い直した相手は、今の質問だけを見る
func TestNamesAreKeptInFollowUps(t *testing.T) {
	r := newRemembering(withProducts(t))
	for question, decision := range map[string]chat.Decision{
		"渋谷店の先月の売上を、店舗別で": choose("get_sales", `{"group_by":["store"],"period":"last_month"}`),
		"新宿店の先月の売上を、店舗別で": choose("get_sales", `{"group_by":["store"],"period":"last_month"}`),
		"関東の先月の売上を、地域別で":  choose("get_sales", `{"group_by":["region"],"period":"last_month"}`),
		"有塩バターの先月の売上は？":   choose("get_sales", `{"product":"有塩バター","group_by":["store"],"period":"this_month"}`),
		"渋谷店の牛乳 1L の予測は？": choose("get_forecast", `{"product":"牛乳 1L","store":"渋谷店","days":28}`),
		"渋谷店の先月の売上は？":     choose("ask_clarification", `{"topic":"dimension","period":"last_month"}`),
		"今月は？":            choose("get_sales", `{"same_target":true,"group_by":["store"],"period":"this_month"}`),
		"先月の売れ筋を教えて":      choose("get_ranking", `{"same_target":false,"period":"last_month"}`),
	} {
		r.decide(question, decision)
	}
	headquarters := t.Context()
	manager := access.Limit(headquarters, access.Store{ID: 1, Name: "新宿店"})
	shibuya, none := []string{"渋谷店"}, []string(nil)
	for _, c := range []struct {
		ctx     context.Context
		earlier []string // 前に答えた質問
		answer  string
		tool    string
		input   string
		named   []string // AI に、続きかどうかを聞く相手
		refusal string   // 空なら答える
	}{
		{headquarters, []string{"渋谷店の先月の売上を、店舗別で"}, "カテゴリ別で", "get_sales", `{"same_target":true,"group_by":["category"],"period":"last_month"}`, shibuya, namedRefusal},
		{headquarters, []string{"渋谷店の先月の売上を、店舗別で"}, "売れ筋は？", "get_ranking", `{"same_target":true}`, shibuya, namedRefusal},
		{headquarters, []string{"関東の先月の売上を、地域別で"}, "店舗別で", "get_sales", `{"same_target":true,"group_by":["store"],"period":"last_month"}`, []string{"関東"}, namedRefusal},
		{headquarters, []string{"有塩バターの先月の売上は？"}, "カテゴリ別で", "get_sales", `{"same_target":true,"group_by":["category"],"period":"last_month"}`, []string{"有塩バター"}, droppedRefusal},
		// 続きが重なっても忘れない。AI の答えに same_target が無ければ、続きとみなす（断りすぎる方へ倒す）
		{headquarters, []string{"渋谷店の先月の売上を、店舗別で", "今月は？"}, "カテゴリ別で", "get_sales", `{"same_target":true,"group_by":["category"],"period":"this_month"}`, shibuya, namedRefusal},
		{headquarters, []string{"渋谷店の先月の売上を、店舗別で"}, "カテゴリ別で", "get_sales", `{"group_by":["category"],"period":"last_month"}`, shibuya, namedRefusal},
		// 名指しで絞れる続き
		{headquarters, []string{"渋谷店の先月の売上を、店舗別で"}, "今月は？", "get_sales", `{"same_target":true,"group_by":["store"],"period":"this_month"}`, shibuya, ""},
		{headquarters, []string{"有塩バターの先月の売上は？"}, "店舗別で", "get_sales", `{"same_target":true,"product":"有塩バター","group_by":["store"],"period":"this_month"}`, []string{"有塩バター"}, ""},
		// 別の話題と、言い直した相手
		{headquarters, []string{"渋谷店の先月の売上を、店舗別で"}, "先月のカテゴリ別の売上は？", "get_sales", `{"same_target":false,"group_by":["category"],"period":"last_month"}`, shibuya, ""},
		{headquarters, []string{"渋谷店の先月の売上を、店舗別で"}, "全店舗のカテゴリ別で", "get_sales", `{"same_target":true,"group_by":["category"],"period":"last_month"}`, shibuya, ""},
		{headquarters, []string{"渋谷店の牛乳 1L の予測は？"}, "新宿店は？", "get_forecast", `{"same_target":true,"product":"牛乳 1L","store":"新宿店","days":28}`, []string{"渋谷店", "牛乳 1L"}, ""},
		{headquarters, []string{"渋谷店の先月の売上を、店舗別で", "先月の売れ筋を教えて"}, "カテゴリ別の売上は？", "get_sales", `{"group_by":["category"],"period":"last_month"}`, none, ""},
		// 聞き返しへの答えでは、AI に聞かずに引き継ぐ（T-623）
		{headquarters, []string{"渋谷店の先月の売上は？"}, "カテゴリ別の売上は？", "get_sales", `{"group_by":["category"],"period":"last_month"}`, none, namedRefusal},
		// 店長の担当の店舗は、どの集計でも満たす
		{manager, []string{"新宿店の先月の売上を、店舗別で"}, "カテゴリ別で", "get_sales", `{"same_target":true,"group_by":["category"],"period":"last_month"}`, []string{"新宿店"}, ""},
	} {
		r.decide(c.answer, choose(c.tool, c.input))
		reply := r.ask(t, c.ctx, r.user(t), append(c.earlier, c.answer)...)
		if previous := r.ai.last(t); previous == nil || !slices.Equal(previous.Named, c.named) {
			t.Errorf("%q →「%s」: AI に渡した直前 %+v（期待する名指しは %q）", c.earlier, c.answer, previous, c.named)
		}
		want := chat.Answered
		if c.refusal != "" {
			want = chat.RefusedOutOfScope
		}
		if reply.Outcome != want || c.refusal != "" && (reply.Message != c.refusal || reply.Result != nil || reply.Report != nil) {
			t.Errorf("%q →「%s」%s %s: %s %q（期待は %s %q）", c.earlier, c.answer, c.tool, c.input, reply.Outcome, reply.Message, want, c.refusal)
		}
	}
}

// T-628（ADR-0021）: 言い直したかは、場所（店舗・地域）と品物（カテゴリ・商品）の組ごとに見る。片方を言い直しても広げても、もう片方の名指しは残る
func TestRestatingOneTargetKeepsTheOther(t *testing.T) {
	r := newRemembering(withProducts(t))
	for question, decision := range map[string]chat.Decision{
		"関東の先月の売上は？":        choose("ask_clarification", `{"topic":"dimension","period":"last_month"}`),
		"飲料の先月の売上は？":        choose("ask_clarification", `{"topic":"dimension","period":"last_month"}`),
		"関東の先月の売上を、地域別で":    choose("get_sales", `{"group_by":["region"],"period":"last_month"}`),
		"渋谷店の有塩バターの今月の売上は？": choose("get_sales", `{"product":"有塩バター","group_by":["store"],"period":"this_month"}`),
		"全店舗で": choose("get_sales", `{"same_target":true,"product":"有塩バター","group_by":["store"],"period":"this_month"}`),
	} {
		r.decide(question, decision)
	}
	for _, c := range []struct {
		earlier []string
		answer  string
		input   string // get_sales の引数
		refusal string // 空なら答える
	}{
		// 場所を言い直すか広げれば、店舗も地域も取り消す
		{[]string{"関東の先月の売上は？"}, "全店舗のカテゴリ別で", `{"group_by":["category"],"period":"last_month"}`, ""},
		{[]string{"関東の先月の売上は？"}, "渋谷店の店舗別で", `{"group_by":["store"],"period":"last_month"}`, ""},
		{[]string{"関東の先月の売上を、地域別で"}, "全国のカテゴリ別で", `{"same_target":true,"group_by":["category"],"period":"last_month"}`, ""},
		{[]string{"関東の先月の売上を、地域別で"}, "すべての店舗のカテゴリ別で", `{"same_target":true,"group_by":["category"],"period":"last_month"}`, ""},
		// 品物も同じ
		{[]string{"飲料の先月の売上は？"}, "有塩バターの店舗別で", `{"product":"有塩バター","group_by":["store"],"period":"this_month"}`, ""},
		{[]string{"渋谷店の有塩バターの今月の売上は？"}, "全商品の店舗別で", `{"same_target":true,"group_by":["store"],"period":"this_month"}`, ""},
		// もう片方は残る。続きが重なっても同じ
		{[]string{"渋谷店の有塩バターの今月の売上は？"}, "全店舗で、地域別にして", `{"same_target":true,"group_by":["region"],"period":"this_month"}`, droppedRefusal},
		{[]string{"渋谷店の有塩バターの今月の売上は？", "全店舗で"}, "地域別にして", `{"same_target":true,"group_by":["region"],"period":"this_month"}`, droppedRefusal},
		{[]string{"渋谷店の有塩バターの今月の売上は？"}, "全商品で、カテゴリ別にして", `{"same_target":true,"group_by":["category"],"period":"this_month"}`, namedRefusal},
	} {
		r.decide(c.answer, choose("get_sales", c.input))
		reply := r.ask(t, t.Context(), r.user(t), append(c.earlier, c.answer)...)
		want := chat.Answered
		if c.refusal != "" {
			want = chat.RefusedOutOfScope
		}
		if reply.Outcome != want || c.refusal != "" && reply.Message != c.refusal {
			t.Errorf("%q →「%s」%s: %s %q（期待は %s %q）", c.earlier, c.answer, c.input, reply.Outcome, reply.Message, want, c.refusal)
		}
	}
}
