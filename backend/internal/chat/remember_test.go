package chat_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/access"
	"storechat/internal/analytics"
	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	forecastpg "storechat/internal/forecast/postgres"
	"storechat/internal/preference"
	preferencepg "storechat/internal/preference/postgres"
	"storechat/internal/usage"
	usagepg "storechat/internal/usage/postgres"
)

// 聞き返しへの答えを覚える（docs/adr/0077-remembered-answers.md）。
// データは e2e/fixture.sql と productRows。「バター」は、有塩バター（221）とバタークッキー（222）で、カテゴリが混ざる。

// remembering は、覚える Service と、その部品。
type remembering struct {
	pool    *pgxpool.Pool
	ai      *followAI
	ledger  *usagepg.Ledger
	saved   *preferencepg.Preferences
	service *chat.Service
}

var rememberDecisions = map[string]chat.Decision{
	"バターの売上は？":    choose("get_sales", `{"product":"バター","group_by":[],"period":"none","compare":"none","from":"","to":""}`),
	"バターの予測は？":    choose("get_forecast", `{"product":"バター","store":"","days":28}`),
	"有塩バター":       choose("get_sales", `{"product":"有塩バター","group_by":[],"period":"none","compare":"none","from":"","to":""}`),
	"有塩バターの予測は？":  choose("get_forecast", `{"product":"有塩バター","store":"","days":28}`),
	"牛乳の売上は？":     choose("get_sales", `{"product":"牛乳 1L","group_by":[],"period":"none","compare":"none","from":"","to":""}`),
	"ミルクの売上は？":    choose("get_sales", `{"product":"ミルク","group_by":[],"period":"none","compare":"none","from":"","to":""}`),
	"今月のミルクの売上は？": choose("get_sales", `{"product":"ミルク","group_by":[],"period":"this_month","compare":"none","from":"","to":""}`),

	"予測を見せて":  choose("get_forecast", `{"product":"","store":"","days":28}`),
	"牛乳の予測は？": choose("get_forecast", `{"product":"牛乳 1L","store":"","days":28}`),

	"今月の売上は？":         choose("ask_clarification", `{"topic":"dimension","period":"this_month","from":"","to":""}`),
	"先月の売上は？":         choose("ask_clarification", `{"topic":"dimension","period":"last_month","from":"","to":""}`),
	"2026 年 9 月の売上は？": choose("ask_clarification", `{"topic":"dimension","period":"none","from":"2026-09-01","to":"2026-09-30"}`),
	"期間の残らない聞き返し":     choose("ask_clarification", `{"topic":"dimension"}`),
	"売上を見せて":          choose("ask_clarification", `{"topic":"period_and_dimension","period":"none","from":"","to":""}`),
	"渋谷店の売上を見せて":      choose("ask_clarification", `{"topic":"period_and_dimension","period":"none","from":"","to":""}`),
	"有塩バターを見せて":       choose("ask_clarification", `{"topic":"period_and_dimension","period":"none","from":"","to":""}`),

	"店舗別で":             choose("get_sales", `{"product":"","group_by":["store"],"period":"none","compare":"none","from":"","to":""}`),
	"今月の店舗別で":          choose("get_sales", `{"product":"","group_by":["store"],"period":"this_month","compare":"none","from":"","to":""}`),
	"今月のカテゴリ別で":        choose("get_sales", `{"product":"","group_by":["category"],"period":"this_month","compare":"none","from":"","to":""}`),
	"2026 年 9 月の店舗別で":  choose("get_sales", `{"product":"","group_by":["store"],"period":"none","compare":"none","from":"2026-09-01","to":"2026-09-30"}`),
	"今月の売れ筋は？":         choose("get_ranking", `{"period":"this_month","n":10,"from":"","to":""}`),
	"競合店の売上は？":         choose("refuse", `{"reason":"competitor_data"}`),
	"先月は？":             choose("get_sales", `{"product":"","group_by":["category"],"period":"last_month","compare":"none","from":"","to":""}`),
	"今月の店舗別で、比べないで":    choose("get_sales", `{"product":"","group_by":["store"],"period":"this_month","compare":"off","from":"","to":""}`),
	"今月の店舗別で、前の年と比べて":  choose("get_sales", `{"product":"","group_by":["store"],"period":"this_month","compare":"previous_year","from":"","to":""}`),
	"今月の売上を月別で":        choose("get_sales", `{"product":"","group_by":["month"],"period":"this_month","compare":"none","from":"","to":""}`),
	"直近 4 週の店舗別で":      choose("get_sales", `{"product":"","group_by":["store"],"period":"last_4_weeks","compare":"none","from":"","to":""}`),
	"2026 年 10 月の店舗別で": choose("get_sales", `{"product":"","group_by":["store"],"period":"none","compare":"none","from":"2026-10-01","to":"2026-10-31"}`),
}

// newRemembering は、pool のデータで答え、同じ DB に覚える Service を作る。
func newRemembering(pool *pgxpool.Pool) *remembering {
	r := &remembering{pool: pool, ai: &followAI{decisions: rememberDecisions}, saved: preferencepg.New(pool),
		ledger: usagepg.NewLedger(pool, usage.Limits{QuestionsPerDay: 1000, YenPerDay: 1000}, time.Now)}
	r.service = r.with(r.saved)
	return r
}

func (r *remembering) with(preferences chat.Preferences) *chat.Service {
	return chat.NewService(chat.Options{AI: r.ai, Sales: analyticspg.NewSales(r.pool), Forecasts: forecastpg.NewReader(r.pool),
		Usage: r.ledger, Memory: r.ledger, Preferences: preferences})
}

func (r *remembering) user(t *testing.T) int {
	t.Helper()
	var id int
	if err := r.pool.QueryRow(t.Context(), "INSERT INTO users (email, sign_in) VALUES ($1, 'password') RETURNING user_id", uuid.NewString()+"@example.com").Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

// ask は、1 つの会話で questions を順に聞き、最後の答えを返す。
func (r *remembering) ask(t *testing.T, ctx context.Context, user int, questions ...string) (last chat.Reply) {
	t.Helper()
	conversation := uuid.NewString()
	for _, question := range questions {
		reply, err := r.service.AnswerIn(ctx, user, conversation, question)
		if err != nil {
			t.Fatalf("%s: %v", question, err)
		}
		last = reply
	}
	return last
}

func (r *remembering) keep(t *testing.T, user int, wanted preference.Preference) {
	t.Helper()
	if _, err := r.saved.Remember(t.Context(), user, wanted); err != nil {
		t.Fatal(err)
	}
}

// usedPreferences は、答えに付いた設定を「覚えた: 文」「使った: 文」にする。
func usedPreferences(reply chat.Reply) []string {
	var found []string
	for _, one := range reply.Preferences {
		status := "使った: "
		if one.Remembered {
			status = "覚えた: "
		}
		found = append(found, status+one.Preference.Text())
	}
	return found
}

func expectReply(t *testing.T, name string, reply chat.Reply, outcome chat.Outcome, preferences ...string) {
	t.Helper()
	if got := usedPreferences(reply); reply.Outcome != outcome || !slices.Equal(got, preferences) {
		t.Errorf("%s: %s %q %q（期待は %s %q）", name, reply.Outcome, reply.Message, got, outcome, preferences)
	}
}

// pick は、候補のうち label のものの条件。
func pick(t *testing.T, reply chat.Reply, label string) chat.GuideRequest {
	t.Helper()
	if reply.Choices != nil {
		for _, item := range reply.Choices.Items {
			if item.Label == label {
				return item.Request
			}
		}
	}
	t.Fatalf("候補に %q がありません: %q", label, choiceLabels(reply))
	return chat.GuideRequest{}
}

func (r *remembering) choose(t *testing.T, user int, request chat.GuideRequest) chat.Reply {
	t.Helper()
	reply, err := r.service.Guide(t.Context(), user, uuid.NewString(), request)
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

// withForecast は、商品 id にも予測を入れる（fixture.sql の予測は、牛乳 1L だけ）。
func withForecast(t *testing.T, pool *pgxpool.Pool, id int) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `INSERT INTO forecasts (run_id, store_id, product_id, target_date, predicted_units, upper_units)
		SELECT (SELECT max(run_id) FROM forecast_runs), store_id, $1, day::date, 1, 2
		FROM stores, generate_series(timestamp '2026-12-01', timestamp '2026-12-28', interval '1 day') AS day`, id); err != nil {
		t.Fatal(err)
	}
}

const butter = "「バター」は、有塩バター"

// T-603: 聞き返しの候補を押すと覚え、次は、売上も予測も、聞き返さずに答える。ほかの候補では覚えない
func TestPickedProductIsRemembered(t *testing.T) {
	pool := withProducts(t)
	withForecast(t, pool, 221)
	r := newRemembering(pool)
	for _, first := range []string{"バターの売上は？", "バターの予測は？"} {
		t.Run(first, func(t *testing.T) {
			user := r.user(t)
			asked := r.ask(t, t.Context(), user, first)
			expectReply(t, "初めて", asked, chat.Clarify)
			picked := r.choose(t, user, pick(t, asked, "有塩バター"))
			expectReply(t, "候補を押したとき", picked, chat.Answered, "覚えた: "+butter)

			sales := r.ask(t, t.Context(), user, "バターの売上は？")
			expectReply(t, "次の売上", sales, chat.Answered, "使った: "+butter)
			if got := filteredIDs(sales); !slices.Equal(got, []int{221}) || sales.Note != "" {
				t.Errorf("覚えた商品で答えるはず: %v %q", got, sales.Note)
			}
			expectReply(t, "次の予測", r.ask(t, t.Context(), user, "バターの予測は？"), chat.Answered, "使った: "+butter)

			// 答えの下の「ほかの候補」
			for _, other := range []chat.Reply{picked, sales} {
				if other.Result == nil {
					continue
				}
				expectReply(t, "ほかの候補", r.choose(t, user, pick(t, other, "バタークッキー")), chat.Answered)
			}
			expectReply(t, "ほかの候補のあと", r.ask(t, t.Context(), user, "バターの売上は？"), chat.Answered, "使った: "+butter)
		})
	}
}

// T-604: 覚える印は、言葉があり、商品が 1 つのときだけ
func TestOnlyOneNamedProductCanBeRemembered(t *testing.T) {
	r := newRemembering(withProducts(t))
	user := r.user(t)
	month := guideDimensions(analytics.Month)
	for name, request := range map[string]chat.GuideRequest{
		"言葉がない":    {Topic: chat.GuideSales, GroupBy: month, Period: analytics.ThisMonth, ProductIDs: []int{221}},
		"商品が 2 つ":  {Topic: chat.GuideSales, GroupBy: month, Period: analytics.ThisMonth, ProductIDs: []int{211, 212}, ProductWord: "ヨーグルト"},
		"予測で言葉がない": {Topic: chat.GuideForecast, ProductID: 101, Days: 7},
		"商品のない種類":  {Topic: chat.GuideRanking, N: 5, Period: analytics.ThisMonth},
	} {
		if _, err := r.service.Guide(t.Context(), user, uuid.NewString(), request); err != nil {
			t.Errorf("%s: 印がなければ答えるはず: %v", name, err)
		}
		request.Remember = true
		if _, err := r.service.Guide(t.Context(), user, uuid.NewString(), request); !errors.Is(err, chat.ErrInvalidGuide) {
			t.Errorf("%s: 誤りのはず: %v", name, err)
		}
	}
}

// T-605: 聞き返しに文章で答えても覚える。違う種類の質問や、言葉に当てはまらない商品では、覚えない
func TestWrittenAnswersAreRemembered(t *testing.T) {
	r := newRemembering(withProducts(t))
	for _, c := range []struct{ question, answer, text string }{
		{"バターの売上は？", "有塩バター", butter},
		{"今月の売上は？", "今月の店舗別で", "売上は、店舗別"},
		{"2026 年 9 月の売上は？", "2026 年 9 月の店舗別で", "売上は、店舗別"},
		{"売上を見せて", "今月のカテゴリ別で", "売上は、今月・カテゴリ別"},
		{"売上を見せて", "店舗別で", "売上は、直近 3 か月・店舗別"},
		{"予測を見せて", "牛乳の予測は？", "予測は、牛乳 1L"},
	} {
		user := r.user(t)
		expectReply(t, c.question+" → "+c.answer, r.ask(t, t.Context(), user, c.question, c.answer), chat.Answered, "覚えた: "+c.text)
		expectReply(t, c.question+"（次）", r.ask(t, t.Context(), user, c.question), chat.Answered, "使った: "+c.text)
	}
	for _, c := range []struct {
		question, next string
		outcome        chat.Outcome
	}{
		{"バターの売上は？", "牛乳の売上は？", chat.Answered},
		{"バターの売上は？", "店舗別で", chat.Answered},
		{"バターの予測は？", "有塩バター", chat.Answered},
		{"今月の売上は？", "牛乳の売上は？", chat.Answered},
		{"売上を見せて", "今月の売れ筋は？", chat.Answered},
		{"売上を見せて", "競合店の売上は？", chat.RefusedNoData},
		{"予測を見せて", "店舗別で", chat.Answered},
		{"牛乳の売上は？", "店舗別で", chat.Answered}, // 直前が聞き返しでない
	} {
		user := r.user(t)
		expectReply(t, c.question+" → "+c.next, r.ask(t, t.Context(), user, c.question, c.next), c.outcome)
		if list, err := r.saved.Of(t.Context(), user); err != nil || len(list) != 0 {
			t.Errorf("%s → %s: 覚えないはず: %+v %v", c.question, c.next, list, err)
		}
	}
}

func expectSales(t *testing.T, name string, reply chat.Reply, from, to string, groupBy ...analytics.Dimension) {
	t.Helper()
	if reply.Result == nil {
		t.Errorf("%s: 売上の答えのはず: %s %q", name, reply.Outcome, reply.Message)
		return
	}
	if !slices.Equal(reply.Result.GroupBy, groupBy) || !reply.Result.From.Equal(*date(from)) || !reply.Result.To.Equal(*date(to)) {
		t.Errorf("%s: %v %s 〜 %s", name, reply.Result.GroupBy, reply.Result.From.Format(time.DateOnly), reply.Result.To.Format(time.DateOnly))
	}
}

// T-606: 期間は質問で言われたもの、切り口は覚えたもの。覚えた「今月」は、そのときのデータの今月
func TestRememberedDimensionUsesTheAskedPeriod(t *testing.T) {
	pool := dbtest.WithFixture(t)
	r := newRemembering(pool)
	user := r.user(t)
	r.ask(t, t.Context(), user, "今月の売上は？", "今月の店舗別で")
	expectSales(t, "先月", r.ask(t, t.Context(), user, "先月の売上は？"), "2026-10-01", "2026-10-31", analytics.Store)
	expectSales(t, "日付", r.ask(t, t.Context(), user, "2026 年 9 月の売上は？"), "2026-09-01", "2026-09-30", analytics.Store)

	r.ask(t, t.Context(), user, "売上を見せて", "今月のカテゴリ別で")
	expectSales(t, "11 月のデータ", r.ask(t, t.Context(), user, "売上を見せて"), "2026-11-01", "2026-11-30", analytics.Category)
	if _, err := pool.Exec(t.Context(), `INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES ('2026-12-05', 6, false, false);
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES ('2026-12-05', 1, 101, 1, 200, 200)`); err != nil {
		t.Fatal(err)
	}
	expectSales(t, "12 月のデータ", r.ask(t, t.Context(), user, "売上を見せて"), "2026-12-01", "2026-12-05", analytics.Category)
}

// T-607: 日付の期間は覚えない。期間が残っていない聞き返しでは、覚えた切り口を使わない
func TestDatesAreNotRemembered(t *testing.T) {
	r := newRemembering(dbtest.WithFixture(t))
	user := r.user(t)
	expectReply(t, "日付で答えたとき", r.ask(t, t.Context(), user, "売上を見せて", "2026 年 9 月の店舗別で"), chat.Answered)
	expectReply(t, "次も聞き返す", r.ask(t, t.Context(), user, "売上を見せて"), chat.Clarify)

	r.ask(t, t.Context(), user, "今月の売上は？", "今月の店舗別で")
	expectReply(t, "期間が残っていない", r.ask(t, t.Context(), user, "期間の残らない聞き返し"), chat.Clarify)
}

// T-608: 使うのは、聞き返すはずの所だけ。答えられないときは、使わずに聞き返す
func TestPreferencesAreUsedOnlyInsteadOfAsking(t *testing.T) {
	r := newRemembering(withProducts(t))
	byCategory := preference.Value{GroupBy: []analytics.Dimension{analytics.Category}}

	t.Run("聞き返さない質問の答えは変わらない", func(t *testing.T) {
		user := r.user(t)
		r.keep(t, user, preference.Preference{Kind: preference.Product, Word: "ミルク", Value: preference.Value{ProductID: 202}})
		r.keep(t, user, preference.Preference{Kind: preference.Dimension, Value: byCategory})
		r.keep(t, user, preference.Preference{Kind: preference.PeriodAndDimension, Value: byCategory})
		milk := r.ask(t, t.Context(), user, "ミルクの売上は？")
		expectReply(t, "ちょうどの名前", milk, chat.Answered)
		if got := filteredIDs(milk); !slices.Equal(got, []int{201}) {
			t.Errorf("ちょうどの名前の商品のはず: %v", got)
		}
		byStore := r.ask(t, t.Context(), user, "今月の店舗別で")
		expectReply(t, "切り口のある質問", byStore, chat.Answered)
		expectSales(t, "切り口のある質問", byStore, "2026-11-01", "2026-11-30", analytics.Store)
	})

	t.Run("使えないときは聞き返す", func(t *testing.T) {
		for _, c := range []struct {
			name, question string
			saved          preference.Preference
		}{
			{"言葉に当てはまらない商品", "バターの売上は？", preference.Preference{Kind: preference.Product, Word: "バター", Value: preference.Value{ProductID: 101}}},
			{"無くなった商品", "予測を見せて", preference.Preference{Kind: preference.ForecastProduct, Value: preference.Value{ProductID: 999}}},
			{"予測のない商品", "予測を見せて", preference.Preference{Kind: preference.ForecastProduct, Value: preference.Value{ProductID: 202}}},
			{"予測のない商品（言葉）", "バターの予測は？", preference.Preference{Kind: preference.Product, Word: "バター", Value: preference.Value{ProductID: 222}}},
			{"名指しした店舗で絞れない", "渋谷店の売上を見せて", preference.Preference{Kind: preference.PeriodAndDimension, Value: byCategory}},
			{"名指しした商品で絞れない", "有塩バターを見せて", preference.Preference{Kind: preference.PeriodAndDimension, Value: byCategory}},
		} {
			user := r.user(t)
			want := r.ask(t, t.Context(), user, c.question)
			r.keep(t, user, c.saved)
			got := r.ask(t, t.Context(), user, c.question)
			expectReply(t, c.name, got, chat.Clarify)
			if got.Message != want.Message || !slices.Equal(choiceLabels(got), choiceLabels(want)) {
				t.Errorf("%s: 覚えていないときと同じ聞き返しのはず: %q %q（期待は %q %q）", c.name, got.Message, choiceLabels(got), want.Message, choiceLabels(want))
			}
		}
	})
}

// T-609: 比べ方は、比べ方を言わずに、ひと月の売上を聞いたときだけ付く
func TestDefaultComparison(t *testing.T) {
	r := newRemembering(withProducts(t))
	user, plain := r.user(t), r.user(t)
	if err := r.saved.SetCompare(t.Context(), user, analytics.PreviousMonth); err != nil {
		t.Fatal(err)
	}
	const text = "使った: ひと月の売上は、前の月と比べる"
	for question, want := range map[string]struct {
		compare     analytics.Comparison
		preferences []string
	}{
		"今月の店舗別で":          {analytics.PreviousMonth, []string{text}},
		"2026 年 10 月の店舗別で": {analytics.PreviousMonth, []string{text}},
		"今月のミルクの売上は？":      {analytics.PreviousMonth, []string{text}},
		"今月の店舗別で、比べないで":    {},
		"今月の店舗別で、前の年と比べて":  {analytics.PreviousYear, nil},
		"今月の売上を月別で":        {},
		"直近 4 週の店舗別で":      {},
		"店舗別で":             {},
	} {
		reply := r.ask(t, t.Context(), user, question)
		expectReply(t, question, reply, chat.Answered, want.preferences...)
		if reply.Result != nil && reply.Result.Compare != want.compare {
			t.Errorf("%s: 比べ方 %q（期待は %q）", question, reply.Result.Compare, want.compare)
		}
	}
	expectReply(t, "選んでいない人の「比べないで」", r.ask(t, t.Context(), plain, "今月の店舗別で、比べないで"), chat.Answered)

	guided := r.choose(t, user, chat.GuideRequest{Topic: chat.GuideSales, GroupBy: guideDimensions(analytics.Store), Period: analytics.ThisMonth})
	expectReply(t, "ガイド", guided, chat.Answered)
	if guided.Result.Compare != "" {
		t.Errorf("ガイドには付けないはず: %q", guided.Result.Compare)
	}

	both := r.ask(t, t.Context(), user, "今月の売上は？", "今月の店舗別で")
	expectReply(t, "覚えたときも付く", both, chat.Answered, text, "覚えた: 売上は、店舗別")
	expectReply(t, "切り口と一緒に使う", r.ask(t, t.Context(), user, "今月の売上は？"), chat.Answered, "使った: 売上は、店舗別", text)
}

// T-610: 覚えた切り口で答えたあとの続きの質問には、実際に流した集計が渡る。覚えた設定そのものは渡さない
func TestFollowUpAfterARememberedAnswer(t *testing.T) {
	r := newRemembering(withProducts(t))
	user := r.user(t)
	r.ask(t, t.Context(), user, "売上を見せて", "今月のカテゴリ別で")
	r.ask(t, t.Context(), user, "バターの売上は？", "有塩バター")
	if err := r.saved.SetCompare(t.Context(), user, analytics.PreviousMonth); err != nil {
		t.Fatal(err)
	}

	r.ask(t, t.Context(), user, "売上を見せて", "先月は？")
	expectPrevious(t, r.ai.last(t), "売上を見せて", "get_sales",
		`{"product":"","store":"","group_by":["category"],"period":"this_month","compare":"none","from":"","to":""}`)

	r.ask(t, t.Context(), user, "バターの売上は？", "先月は？")
	expectPrevious(t, r.ai.last(t), "バターの売上は？", "get_sales", string(rememberDecisions["バターの売上は？"].Input))
}

// T-611: ほかの人の設定は使わない。店長が覚えた設定で答えても、担当の店舗だけ
func TestPreferencesDoNotWidenWhatIsSeen(t *testing.T) {
	r := newRemembering(dbtest.WithFixture(t))
	user, other := r.user(t), r.user(t)
	r.ask(t, t.Context(), user, "売上を見せて", "今月のカテゴリ別で")
	expectReply(t, "ほかの人", r.ask(t, t.Context(), other, "売上を見せて"), chat.Clarify)

	manager := access.Limit(t.Context(), access.Store{ID: 1, Name: "新宿店"})
	for who, c := range map[string]struct {
		ctx    context.Context
		amount int64
	}{"本部": {t.Context(), 2700}, "店長": {manager, 900}} {
		reply := r.ask(t, c.ctx, user, "売上を見せて")
		expectReply(t, who, reply, chat.Answered, "使った: 売上は、今月・カテゴリ別")
		if reply.Result == nil || len(reply.Result.Rows) != 1 || reply.Result.Rows[0].SalesAmount != c.amount {
			t.Errorf("%s: 11 月の飲料は %d 円のはず: %+v", who, c.amount, reply.Result)
		}
	}
}

// brokenPreferences は、読むか書くかに失敗する。
type brokenPreferences struct {
	chat.Preferences
	reading, writing error
}

func (b brokenPreferences) Of(ctx context.Context, userID int) ([]preference.Preference, error) {
	if b.reading != nil {
		return nil, b.reading
	}
	return b.Preferences.Of(ctx, userID)
}

func (b brokenPreferences) Remember(ctx context.Context, userID int, wanted preference.Preference) (preference.Preference, error) {
	if b.writing != nil {
		return preference.Preference{}, b.writing
	}
	return b.Preferences.Remember(ctx, userID, wanted)
}

// T-612: 読めないときは聞き返し、書けないときは「覚えた」を付けずに答える
func TestAnswersSurviveBrokenPreferences(t *testing.T) {
	r := newRemembering(withProducts(t))
	user := r.user(t)
	r.service = r.with(brokenPreferences{Preferences: r.saved, writing: errors.New("書けない")})
	expectReply(t, "文章で答えたとき", r.ask(t, t.Context(), user, "売上を見せて", "店舗別で"), chat.Answered)
	expectReply(t, "候補を押したとき", r.choose(t, user, pick(t, r.ask(t, t.Context(), user, "バターの売上は？"), "有塩バター")), chat.Answered)

	r.keep(t, user, preference.Preference{Kind: preference.Product, Word: "バター", Value: preference.Value{ProductID: 221}})
	r.service = r.with(brokenPreferences{Preferences: r.saved, reading: errors.New("読めない")})
	expectReply(t, "読めないとき", r.ask(t, t.Context(), user, "バターの売上は？"), chat.Clarify)
}

// T-613: 会話を消しても、覚えた設定は残る
func TestPreferencesOutliveTheConversation(t *testing.T) {
	r := newRemembering(withProducts(t))
	user, conversation := r.user(t), uuid.NewString()
	for _, question := range []string{"バターの売上は？", "有塩バター"} {
		if _, err := r.service.AnswerIn(t.Context(), user, conversation, question); err != nil {
			t.Fatal(err)
		}
	}
	if deleted, err := r.ledger.DeleteConversation(t.Context(), user, conversation); err != nil || !deleted {
		t.Fatalf("会話を消せません: %v %v", deleted, err)
	}
	expectReply(t, "会話を消したあと", r.ask(t, t.Context(), user, "バターの売上は？"), chat.Answered, "使った: "+butter)
}

// 前の質問で名指しした相手や、AI が落とした商品の名前を、覚えた設定で上書きしない

func (r *remembering) decide(question string, decision chat.Decision) {
	all := map[string]chat.Decision{question: decision}
	for key, value := range r.ai.decisions {
		if key != question {
			all[key] = value
		}
	}
	r.ai.decisions = all
}

// T-608: 聞き返しが続いても、前の質問で名指しした店舗や商品を忘れない
func TestNamesInEarlierQuestionsAreNotForgotten(t *testing.T) {
	r := newRemembering(withProducts(t))
	again := choose("ask_clarification", `{"topic":"dimension","period":"last_month","from":"","to":""}`)
	r.decide("渋谷店の先月の売上は？", again)
	r.decide("有塩バターの先月の様子は？", again)
	r.decide("おまかせで", again)
	r.decide("合計でいい", again)
	for _, first := range []string{"渋谷店の先月の売上は？", "有塩バターの先月の様子は？"} {
		user := r.user(t)
		r.keep(t, user, preference.Preference{Kind: preference.Dimension, Value: preference.Value{GroupBy: []analytics.Dimension{analytics.Category}}})
		expectReply(t, first, r.ask(t, t.Context(), user, first), chat.Clarify)
		expectReply(t, first+" → おまかせ", r.ask(t, t.Context(), user, first, "おまかせで"), chat.Clarify)
		expectReply(t, first+" → おまかせ → 合計", r.ask(t, t.Context(), user, first, "おまかせで", "合計でいい"), chat.Clarify)
		expectReply(t, "名指しのない質問", r.ask(t, t.Context(), user, "おまかせで"), chat.Answered, "使った: 売上は、カテゴリ別")
	}
}

// T-608: 質問にある商品の名前を AI が落とすか縮めたら、覚えた商品の予測を出さずに聞き返す
func TestNamedProductsWinOverTheRememberedForecast(t *testing.T) {
	pool := withProducts(t)
	withForecast(t, pool, 221)
	r := newRemembering(pool)
	r.decide("有塩バターと牛乳 1L の予測は？", choose("get_forecast", `{"product":"","store":"","days":28}`))
	r.decide("バタークッキーの予測は？", choose("get_forecast", `{"product":"バター","store":"","days":28}`))
	r.decide("おまかせで", choose("get_forecast", `{"product":"","store":"","days":28}`))
	user := r.user(t)
	r.keep(t, user, preference.Preference{Kind: preference.ForecastProduct, Value: preference.Value{ProductID: 101}})
	r.keep(t, user, preference.Preference{Kind: preference.Product, Word: "バター", Value: preference.Value{ProductID: 221}})
	expectReply(t, "商品が 2 つ", r.ask(t, t.Context(), user, "有塩バターと牛乳 1L の予測は？"), chat.Clarify)
	expectReply(t, "商品が 2 つ → おまかせ", r.ask(t, t.Context(), user, "有塩バターと牛乳 1L の予測は？", "おまかせで"), chat.Clarify)
	expectReply(t, "縮めた名前", r.ask(t, t.Context(), user, "バタークッキーの予測は？"), chat.Clarify)
	expectReply(t, "名指しのない質問", r.ask(t, t.Context(), user, "予測を見せて"), chat.Answered, "使った: 予測は、牛乳 1L")
	expectReply(t, "そのままの言葉", r.ask(t, t.Context(), user, "バターの予測は？"), chat.Answered, "使った: "+butter)
}

// T-608: 覚えた切り口では答えられないとき（期間が読めない・行が多すぎる）は、断らずに聞き返す
func TestUnusablePreferencesAskAgain(t *testing.T) {
	pool := withProducts(t)
	if _, err := pool.Exec(t.Context(), `INSERT INTO products (product_id, product_name, category_id, base_price)
			SELECT 1000 + n, '商品 ' || n, 1, 100 FROM generate_series(1, 5001) AS n;
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) SELECT '2026-11-30', 1, 1000 + n, 1, 100, 100 FROM generate_series(1, 5001) AS n`); err != nil {
		t.Fatal(err)
	}
	r := newRemembering(pool)
	r.decide("2026 年 9 月からの売上は？", choose("ask_clarification", `{"topic":"dimension","period":"none","from":"2026-09-01","to":""}`))
	user := r.user(t)
	r.keep(t, user, preference.Preference{Kind: preference.Dimension, Value: preference.Value{GroupBy: []analytics.Dimension{analytics.Product}}})
	want := r.ask(t, t.Context(), r.user(t), "今月の売上は？")
	for _, question := range []string{"2026 年 9 月からの売上は？", "今月の売上は？"} {
		got := r.ask(t, t.Context(), user, question)
		expectReply(t, question, got, chat.Clarify)
		if got.Message != want.Message {
			t.Errorf("%s: 覚えていないときと同じ聞き返しのはず: %q（期待は %q）", question, got.Message, want.Message)
		}
	}
	// 聞き返しに答えれば、覚え直す
	expectReply(t, "覚え直す", r.ask(t, t.Context(), user, "今月の売上は？", "今月の店舗別で"), chat.Answered, "覚えた: 売上は、店舗別")
}

// T-605: 「予測を見せて」に、前に覚えた言葉（バター）で答えても、その商品を覚える
func TestForecastAnswerThroughARememberedWord(t *testing.T) {
	pool := withProducts(t)
	withForecast(t, pool, 221)
	r := newRemembering(pool)
	user := r.user(t)
	r.keep(t, user, preference.Preference{Kind: preference.Product, Word: "バター", Value: preference.Value{ProductID: 221}})
	expectReply(t, "言葉で答えたとき", r.ask(t, t.Context(), user, "予測を見せて", "バターの予測は？"), chat.Answered, "使った: "+butter, "覚えた: 予測は、有塩バター")
	expectReply(t, "次", r.ask(t, t.Context(), user, "予測を見せて"), chat.Answered, "使った: 予測は、有塩バター")
}

// T-609: 候補に付いた比べ方は、押したときの設定に合わせ、使ったことを答えに付ける。自分で言った比べ方は、そのまま
func TestChoicesFollowTheDefaultComparison(t *testing.T) {
	r := newRemembering(withProducts(t))
	r.decide("今月のバターの売上は？", choose("get_sales", `{"product":"バター","group_by":[],"period":"this_month","compare":"none","from":"","to":""}`))
	r.decide("今月のバターの売上を、前の月と比べて", choose("get_sales", `{"product":"バター","group_by":[],"period":"this_month","compare":"previous_month","from":"","to":""}`))
	const compared = "使った: ひと月の売上は、前の月と比べる"
	set := func(user int, compare analytics.Comparison) {
		t.Helper()
		if err := r.saved.SetCompare(t.Context(), user, compare); err != nil {
			t.Fatal(err)
		}
	}
	expect := func(name string, reply chat.Reply, compare analytics.Comparison, preferences ...string) {
		t.Helper()
		expectReply(t, name, reply, chat.Answered, preferences...)
		if reply.Result != nil && reply.Result.Compare != compare {
			t.Errorf("%s: 比べ方 %q（期待は %q）", name, reply.Result.Compare, compare)
		}
	}
	user := r.user(t)
	set(user, analytics.PreviousMonth)
	asked := r.ask(t, t.Context(), user, "今月のバターの売上は？")
	picked := r.choose(t, user, pick(t, asked, "有塩バター"))
	expect("聞き返しの候補", picked, analytics.PreviousMonth, compared, "覚えた: "+butter)
	expect("ほかの候補", r.choose(t, user, pick(t, picked, "バタークッキー")), analytics.PreviousMonth, compared)

	set(user, analytics.PreviousYear)
	expect("比べ方を変えたあと", r.choose(t, user, pick(t, picked, "バタークッキー")), analytics.PreviousYear, "使った: ひと月の売上は、前年の同じ月と比べる")
	set(user, "")
	expect("比べ方を消したあと", r.choose(t, user, pick(t, picked, "バタークッキー")), "")

	other := r.user(t)
	set(other, analytics.PreviousYear)
	said := r.ask(t, t.Context(), other, "今月のバターの売上を、前の月と比べて")
	expect("自分で言った比べ方", r.choose(t, other, pick(t, said, "有塩バター")), analytics.PreviousMonth, "覚えた: "+butter)
}
