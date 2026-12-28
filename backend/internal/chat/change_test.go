package chat_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	"storechat/internal/access"
	"storechat/internal/analytics"
	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
)

// changeSales は、売上の差だけを、決めた答えに差し替える（計算は analytics のテスト）。渡された指定も覚える。
type changeSales struct {
	*analyticspg.Sales
	change  analytics.SalesChange
	err     error
	queries []analytics.ChangeQuery
}

func (s *changeSales) SalesChange(_ context.Context, query analytics.ChangeQuery) (analytics.SalesChange, error) {
	s.queries = append(s.queries, query)
	change := s.change
	if query.Compare != "" {
		change.Compare = query.Compare
	}
	return change, s.err
}

// novemberChange は、2026-11 を前の年の同じ月と比べた、売上の差。客数の分と客単価の分を渡す。
func novemberChange(before, customers, spend int64) analytics.SalesChange {
	return analytics.SalesChange{
		From: eventDay("2026-11-01"), To: eventDay("2026-11-30"), CompareFrom: eventDay("2025-11-01"), CompareTo: eventDay("2025-11-30"),
		Compare: analytics.PreviousYear, Before: analytics.Traffic{Sales: before}, Now: analytics.Traffic{Sales: before + customers + spend},
		Split: &analytics.Split{Customers: customers, Spend: spend},
	}
}

func withChange(t *testing.T, change analytics.SalesChange) *changeSales {
	t.Helper()
	return &changeSales{Sales: analyticspg.NewSales(dbtest.WithFixture(t)), change: change}
}

func askWhy(t *testing.T, ctx context.Context, sales chat.Sales, question, input string) chat.Reply {
	t.Helper()
	service := chat.NewService(chat.Options{AI: &fakeAI{decision: choose("get_sales_change", input)}, Sales: sales})
	reply, err := service.Answer(ctx, 1, question)
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

const lastMonthYear = `{"store":"","compare":"previous_year","period":"none","month":""}`

// T-675: 結論の 1 文は、減った・増えた・ほぼ同じと、客数・客単価・両方を言い分ける（docs/adr/0080-why-sales-changed.md）
func TestSalesChangeHeadline(t *testing.T) {
	unsplit := novemberChange(100_000_000, -5_000_000, 0)
	unsplit.Split = nil
	partial := novemberChange(100_000_000, -5_000_000, 0)
	partial.To, partial.CompareTo = eventDay("2026-11-20"), eventDay("2025-11-20")
	october := novemberChange(100_000_000, -5_000_000, 0)
	october.CompareFrom, october.CompareTo = eventDay("2026-10-01"), eventDay("2026-10-31")
	for _, c := range []struct {
		name, input, message string
		change               analytics.SalesChange
	}{
		{"客数が減った", lastMonthYear, "2026年11月の売上が前年の同じ月より 438 万円（3.3%）減ったのは、主に客数が減ったためです。", novemberChange(132_994_421, -4_581_566, 205_746)},
		{"客単価が上がった", lastMonthYear, "2026年11月の売上が前年の同じ月より 450 万円（4.5%）増えたのは、主に客単価が上がったためです。", novemberChange(100_000_000, 500_000, 4_000_000)},
		{"両方が減った", lastMonthYear, "2026年11月の売上が前年の同じ月より 600 万円（6.0%）減ったのは、客数が減り、客単価も下がったためです。", novemberChange(100_000_000, -4_000_000, -2_000_000)},
		{"小さい方が 3 分の 1 に届かない", lastMonthYear, "2026年11月の売上が前年の同じ月より 600 万円（6.0%）減ったのは、主に客数が減ったためです。", novemberChange(100_000_000, -4_100_000, -1_900_000)},
		{"両方が増えた", lastMonthYear, "2026年11月の売上が前年の同じ月より 600 万円（6.0%）増えたのは、客数が増え、客単価も上がったためです。", novemberChange(100_000_000, 3_000_000, 3_000_000)},
		{"ほぼ同じ", lastMonthYear, "2026年11月の売上は、前年の同じ月とほぼ同じです（+0.1%）。", novemberChange(100_000_000, 1_000_000, -900_000)},
		{"客数が分からない", lastMonthYear, "2026年11月の売上は、前年の同じ月より 500 万円（5.0%）減りました。", unsplit},
		{"1 万円に届かない", lastMonthYear, "2026年11月の売上が前年の同じ月より 2,000 円（40.0%）減ったのは、主に客数が減ったためです。", novemberChange(5000, -2500, 500)},
		{"月の途中まで", lastMonthYear, "2026年11月の売上（20 日まで）が前年の同じ期間より 500 万円（5.0%）減ったのは、主に客数が減ったためです。", partial},
		{"前の月と", `{"store":"","compare":"previous_month","period":"this_month","month":""}`, "2026年11月の売上が前の月より 500 万円（5.0%）減ったのは、主に客数が減ったためです。", october},
		{"店舗", `{"store":"渋谷","compare":"previous_year","period":"none","month":"2026-11"}`, "渋谷店の2026年11月の売上が前年の同じ月より 500 万円（5.0%）減ったのは、主に客数が減ったためです。", novemberChange(100_000_000, -5_000_000, 0)},
	} {
		t.Run(c.name, func(t *testing.T) {
			reply := askWhy(t, t.Context(), withChange(t, c.change), "売上が動いたのはなぜ？", c.input)
			if reply.Outcome != chat.Answered || reply.Message != c.message {
				t.Errorf("%s\n得た: %s\n期待: %s", reply.Outcome, reply.Message, c.message)
			}
			if _, ok := reply.Report.(analytics.SalesChange); !ok {
				t.Errorf("結果の型: %T", reply.Report)
			}
		})
	}
}

// T-675: 比べ方を言われていなければ前の年の同じ月、期間を言われていなければデータの最後の月で比べる
func TestSalesChangeQuery(t *testing.T) {
	two, october, november26 := 2, eventDay("2026-10-01"), eventDay("2026-11-01")
	for _, c := range []struct {
		input string
		want  analytics.ChangeQuery
	}{
		{`{"store":"","compare":"none","period":"none","month":""}`, analytics.ChangeQuery{Compare: analytics.PreviousYear}},
		{`{"store":"","compare":"previous_month","period":"this_month","month":""}`, analytics.ChangeQuery{Compare: analytics.PreviousMonth, Month: &november26}},
		{`{"store":"渋谷店","compare":"previous_year","period":"last_month","month":""}`, analytics.ChangeQuery{Compare: analytics.PreviousYear, Month: &october, Store: &two}},
		{`{"store":"","compare":"previous_year","period":"none","month":"2026-10"}`, analytics.ChangeQuery{Compare: analytics.PreviousYear, Month: &october}},
	} {
		sales := withChange(t, novemberChange(100, -10, 0))
		askWhy(t, t.Context(), sales, "売上が動いたのはなぜ？", c.input)
		if len(sales.queries) != 1 || !reflect.DeepEqual(sales.queries[0], c.want) {
			t.Errorf("%s: %+v", c.input, sales.queries)
		}
	}
}

// T-676: 数字を出せないときは、そのことを返す。地域・カテゴリ・商品の名指しは、絞れないので断る（ADR-0021）
func TestSalesChangeRefusals(t *testing.T) {
	headquarters := t.Context()
	manager := access.Limit(headquarters, access.Store{ID: 1, Name: "新宿店"})
	for _, c := range []struct {
		name            string
		ctx             context.Context
		question, input string
		err             error
		outcome         chat.Outcome
		message         string
	}{
		{"データの期間の外", headquarters, "2030 年 1 月の売上が減ったのはなぜ？", `{"store":"","compare":"previous_year","period":"none","month":"2030-01"}`, nil, chat.RefusedNoData, ""},
		{"比べるデータが無い", headquarters, "売上が減ったのはなぜ？", lastMonthYear, analytics.ErrNoComparison, chat.RefusedNoData, "比べる期間のデータがないので、売上が動いた理由を出せません。"},
		{"ない店舗", headquarters, "売上が減ったのはなぜ？", `{"store":"存在しない店","compare":"none","period":"none","month":""}`, nil, chat.RefusedNoData, "その名前の店舗は見つかりません。"},
		{"一覧にない比べ方", headquarters, "売上が減ったのはなぜ？", `{"store":"","compare":"budget","period":"none","month":""}`, nil, chat.RefusedOutOfScope, "その集計は、まだできません。"},
		{"一覧にない引数", headquarters, "売上が減ったのはなぜ？", `{"store":"","compare":"none","period":"none","month":"","sql":"x"}`, nil, chat.RefusedOutOfScope, "その集計は、まだできません。"},
		{"地域の名指し", headquarters, "関東の売上が減ったのはなぜ？", lastMonthYear, nil, chat.RefusedOutOfScope, namedRefusal},
		{"カテゴリの名指し", headquarters, "飲料の売上が減ったのはなぜ？", lastMonthYear, nil, chat.RefusedOutOfScope, namedRefusal},
		{"商品の名指し", headquarters, "緑茶 500ml の売上が減ったのはなぜ？", lastMonthYear, nil, chat.RefusedOutOfScope, ""},
		{"AI が店舗を落とした", headquarters, "渋谷店の売上が減ったのはなぜ？", lastMonthYear, nil, chat.RefusedOutOfScope, namedRefusal},
		{"店長が、ほかの店舗", manager, "渋谷店の売上が減ったのはなぜ？", lastMonthYear, nil, chat.RefusedOutOfScope, "見られるのは、担当の店舗のデータだけです。"},
		{"AI が、店長にほかの店舗を渡した", manager, "売上が減ったのはなぜ？", `{"store":"渋谷店","compare":"none","period":"none","month":""}`, access.ErrForbidden, chat.RefusedOutOfScope, "見られるのは、担当の店舗のデータだけです。"},
	} {
		t.Run(c.name, func(t *testing.T) {
			sales := withChange(t, novemberChange(100, -10, 0))
			sales.err = c.err
			reply := askWhy(t, c.ctx, sales, c.question, c.input)
			if reply.Outcome != c.outcome || !strings.HasPrefix(reply.Message, c.message) || reply.Report != nil {
				t.Errorf("得た: %s %q %+v", reply.Outcome, reply.Message, reply.Report)
			}
		})
	}
	if reply := askWhy(t, manager, withChange(t, novemberChange(100, -10, 0)), "新宿店の売上が減ったのはなぜ？", lastMonthYear); reply.Outcome != chat.Answered || !strings.HasPrefix(reply.Message, "新宿店の2026年11月の売上が") {
		t.Errorf("店長の、担当の店舗: %s %q", reply.Outcome, reply.Message)
	}
}

// T-677: 「どう計算した？」に、差の分け方を答える。案内と、AI に渡す道具に入る
func TestSalesChangeCanBeExplained(t *testing.T) {
	conditions := chat.ConditionsOf(chat.Reply{Outcome: chat.Answered, Report: novemberChange(100, -10, 0)})
	for _, want := range []chat.Condition{
		{Label: "期間", Value: "2026-11-01 〜 2026-11-30"},
		{Label: "比べる期間", Value: "2025-11-01 〜 2025-11-30"},
		{Label: "客数の分", Value: "（今の客数 − 前の客数）× 前の客単価"},
		{Label: "客単価の分", Value: "売上の差 − 客数の分"},
	} {
		if !slices.Contains(conditions, want) {
			t.Errorf("%+v が無い: %+v", want, conditions)
		}
	}
	if !slices.ContainsFunc(chat.Tools(), func(tool chat.ToolDefinition) bool { return tool.Name == "get_sales_change" }) {
		t.Error("AI に渡す道具に、get_sales_change が無い")
	}
	service := chat.NewService(chat.Options{AI: &fakeAI{decision: choose("refuse", `{"reason":"capabilities"}`)}, Sales: withChange(t, novemberChange(100, -10, 0))})
	reply, err := service.Answer(t.Context(), 1, "何ができるの？")
	if err != nil || !strings.Contains(reply.Message, "売上が動いた理由") {
		t.Errorf("案内: %q %v", reply.Message, err)
	}
}
