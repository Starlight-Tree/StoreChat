package chat_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	forecastpg "storechat/internal/forecast/postgres"
)

func eventDay(text string) time.Time {
	day, err := time.Parse(time.DateOnly, text)
	if err != nil {
		panic(err)
	}
	return day
}

// eventSales は、行事の発注の期限だけを、決めた一覧に差し替える（一覧の計算は analytics/postgres のテスト）。店舗の指定も覚える。
type eventSales struct {
	*analyticspg.Sales
	report analytics.EventReport
	err    error
	stores []*int
}

func (s *eventSales) EventDeadlines(_ context.Context, store *int) (analytics.EventReport, error) {
	s.stores = append(s.stores, store)
	report := analytics.EventReport{AsOf: s.report.AsOf}
	for _, row := range s.report.Rows {
		if store == nil || row.StoreID == *store {
			report.Rows = append(report.Rows, row)
		}
	}
	return report, s.err
}

// 冬至は新宿店と渋谷店、クリスマスは新宿店が足りない
func eventRows() (pumpkinShinjuku, pumpkinShibuya, cake analytics.EventRow) {
	pumpkinShinjuku = analytics.EventRow{EventName: "冬至", EventDate: eventDay("2026-12-22"), StoreID: 1, StoreName: "新宿店", ProductID: 204, ProductName: "冬至かぼちゃ",
		Delivery: eventDay("2026-12-21"), OrderBy: eventDay("2026-12-14"), DaysLeft: 14, Needed: 211.6, Shortfall: 212}
	pumpkinShibuya = pumpkinShinjuku
	pumpkinShibuya.StoreID, pumpkinShibuya.StoreName, pumpkinShibuya.OrderBy, pumpkinShibuya.DaysLeft = 2, "渋谷店", eventDay("2026-12-15"), 15
	cake = analytics.EventRow{EventName: "クリスマス", EventDate: eventDay("2026-12-24"), StoreID: 1, StoreName: "新宿店", ProductID: 205, ProductName: "クリスマスケーキ",
		Delivery: eventDay("2026-12-24"), OrderBy: eventDay("2026-12-17"), DaysLeft: 17, Needed: 60.8, Shortfall: 61}
	return pumpkinShinjuku, pumpkinShibuya, cake
}

func withEventSales(t *testing.T) *eventSales {
	t.Helper()
	first, second, cake := eventRows()
	return &eventSales{Sales: analyticspg.NewSales(dbtest.WithFixture(t)),
		report: analytics.EventReport{AsOf: eventDay("2026-11-30"), Rows: []analytics.EventRow{first, second, cake}}}
}

func askEvents(t *testing.T, ctx context.Context, sales chat.Sales, question, input string) chat.Reply {
	t.Helper()
	service := chat.NewService(chat.Options{AI: &fakeAI{decision: choose("get_event_deadlines", input)}, Sales: sales})
	reply, err := service.Answer(ctx, 1, question)
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

// T-653: 行事か商品の言葉と、店舗の名前で絞り、一覧と同じ行を返す。どれに当てはまるかは、アプリが名前で照らす（docs/adr/0079-event-order-deadline.md）
func TestEventDeadlineQuestions(t *testing.T) {
	first, second, cake := eventRows()
	for _, c := range []struct {
		name, input, message string
		rows                 []analytics.EventRow
	}{
		{"何も言われていなければ、全部", `{"event":"","store":""}`, "28 日先までの行事の、発注の期限と、足りない見込みの数です。", []analytics.EventRow{first, second, cake}},
		{"行事の名前", `{"event":"クリスマス","store":""}`, "クリスマスの、発注の期限と、足りない見込みの数です。", []analytics.EventRow{cake}},
		{"商品の名前", `{"event":"クリスマスケーキ","store":""}`, "クリスマスの、発注の期限と、足りない見込みの数です。", []analytics.EventRow{cake}},
		{"商品の名前の一部", `{"event":"かぼちゃ","store":""}`, "冬至の、発注の期限と、足りない見込みの数です。", []analytics.EventRow{first, second}},
		{"行事の名前を含む言葉", `{"event":"冬至の商品","store":""}`, "冬至の、発注の期限と、足りない見込みの数です。", []analytics.EventRow{first, second}},
		{"店舗", `{"event":"","store":"渋谷"}`, "渋谷店の、28 日先までの行事の、発注の期限と、足りない見込みの数です。", []analytics.EventRow{second}},
		{"行事と店舗", `{"event":"冬至","store":"新宿店"}`, "新宿店の、冬至の、発注の期限と、足りない見込みの数です。", []analytics.EventRow{first}},
	} {
		t.Run(c.name, func(t *testing.T) {
			reply := askEvents(t, t.Context(), withEventSales(t), "質問", c.input)
			report, ok := reply.Report.(analytics.EventReport)
			if reply.Outcome != chat.Answered || reply.Message != c.message || !ok || !report.AsOf.Equal(eventDay("2026-11-30")) || !reflect.DeepEqual(report.Rows, c.rows) {
				t.Errorf("%s %q\n得た: %+v\n期待: %+v", reply.Outcome, reply.Message, reply.Report, c.rows)
			}
		})
	}
}

// T-663: 「行事の商品」のように、どの行事かを言っていない言葉は、何も言われていないのと同じに扱う
func TestEventDeadlineQuestionsWithoutAnEventName(t *testing.T) {
	first, second, cake := eventRows()
	for _, word := range []string{"行事", "行事の商品", "行事商品", "商品"} {
		reply := askEvents(t, t.Context(), withEventSales(t), "行事の商品の、発注の期限を教えて", `{"event":"`+word+`","store":""}`)
		report, _ := reply.Report.(analytics.EventReport)
		if reply.Outcome != chat.Answered || reply.Message != "28 日先までの行事の、発注の期限と、足りない見込みの数です。" || !reflect.DeepEqual(report.Rows, []analytics.EventRow{first, second, cake}) {
			t.Errorf("「%s」: %s %q %+v", word, reply.Outcome, reply.Message, reply.Report)
		}
	}
}

// T-654: 当てはまる行がないときと、出せないときは、数字を出さずに、そのことを返す
func TestEventDeadlineQuestionsWithoutRows(t *testing.T) {
	full, empty, broken := withEventSales(t), withEventSales(t), withEventSales(t)
	empty.report.Rows = nil
	broken.err = analytics.ErrNoOutlook
	for _, c := range []struct {
		name    string
		sales   *eventSales
		input   string
		outcome chat.Outcome
		message string
	}{
		{"28 日先より後の行事か、知らない行事", full, `{"event":"節分","store":""}`, chat.RefusedNoData,
			"「節分」は見つかりません。出せるのは、28 日先（12/28）までの行事で、足りない見込みの商品だけです。"},
		{"足りている店舗", full, `{"event":"クリスマス","store":"渋谷店"}`, chat.RefusedNoData,
			"渋谷店の「クリスマス」は見つかりません。出せるのは、28 日先（12/28）までの行事で、足りない見込みの商品だけです。"},
		{"足りない見込みがない", empty, `{"event":"","store":""}`, chat.RefusedNoData, "28 日先（12/28）までの行事で、足りない見込みの商品はありません。"},
		{"在庫と予測がそろっていない", broken, `{"event":"","store":""}`, chat.RefusedNoData, "行事の発注の期限を出せません。在庫と予測が、まだそろっていません。"},
		{"ない店舗", full, `{"event":"","store":"存在しない店"}`, chat.RefusedNoData, "その名前の店舗は見つかりません。"},
		{"一覧にない引数", full, `{"event":"","store":"","sql":"x"}`, chat.RefusedOutOfScope, "その集計は、まだできません。"},
	} {
		t.Run(c.name, func(t *testing.T) {
			reply := askEvents(t, t.Context(), c.sales, "質問", c.input)
			if reply.Outcome != c.outcome || !strings.HasPrefix(reply.Message, c.message) || reply.Report != nil {
				t.Errorf("得た: %s %q %+v", reply.Outcome, reply.Message, reply.Report)
			}
		})
	}
}

// T-655: 店舗の名指しは、店舗ごとの行が並ぶので答える。地域とカテゴリの名指しは、絞れないので断る（ADR-0021）。
// 店長には担当の店舗だけを返し、ほかの店舗の質問は、AI を呼ばずに断る
func TestEventDeadlineQuestionsKeepTheNamedScope(t *testing.T) {
	headquarters := t.Context()
	manager := access.Limit(headquarters, access.Store{ID: 1, Name: "新宿店"})
	for _, c := range []struct {
		ctx             context.Context
		question, input string
		outcome         chat.Outcome
		message         string
	}{
		{headquarters, "渋谷店の冬至の発注はいつまで？", `{"event":"冬至","store":"渋谷店"}`, chat.Answered, ""},
		{headquarters, "渋谷店の冬至の発注はいつまで？", `{"event":"冬至","store":""}`, chat.Answered, ""},
		{headquarters, "関東の冬至の発注はいつまで？", `{"event":"冬至","store":""}`, chat.RefusedOutOfScope, namedRefusal},
		{headquarters, "飲料の行事の発注はいつまで？", `{"event":"","store":""}`, chat.RefusedOutOfScope, namedRefusal},
		{manager, "新宿店の冬至の発注はいつまで？", `{"event":"冬至","store":""}`, chat.Answered, ""},
		{manager, "渋谷店の冬至の発注はいつまで？", `{"event":"冬至","store":"渋谷店"}`, chat.RefusedOutOfScope, "見られるのは、担当の店舗のデータだけです。"},
	} {
		reply := askEvents(t, c.ctx, withEventSales(t), c.question, c.input)
		if reply.Outcome != c.outcome || c.message != "" && reply.Message != c.message {
			t.Errorf("「%s」%s: %s %q", c.question, c.input, reply.Outcome, reply.Message)
		}
	}
	// AI が、質問にないほかの店舗を渡しても、店長には出さない
	forbidden := withEventSales(t)
	forbidden.err = access.ErrForbidden
	if reply := askEvents(t, manager, forbidden, "行事の発注はいつまで？", `{"event":"","store":"渋谷店"}`); reply.Outcome != chat.RefusedOutOfScope || reply.Report != nil {
		t.Errorf("店長に、ほかの店舗: %s %q", reply.Outcome, reply.Message)
	}
}

// T-656: 「どう計算した？」に、行事の発注の期限と、行事の商品の予測の作り方を答える。行事の商品の予測は LightGBM ではない
func TestEventAnswersCanBeExplained(t *testing.T) {
	values := func(conditions []chat.Condition, label string) string {
		i := slices.IndexFunc(conditions, func(c chat.Condition) bool { return c.Label == label })
		if i < 0 {
			return ""
		}
		return conditions[i].Value
	}
	first, second, cake := eventRows()
	conditions := chat.ConditionsOf(chat.Reply{Outcome: chat.Answered, Report: analytics.EventReport{
		AsOf: eventDay("2026-11-30"), Rows: []analytics.EventRow{first, second, cake}}})
	for label, want := range map[string]string{
		"対象":      "冬至かぼちゃ（冬至 2026-12-22）、クリスマスケーキ（クリスマス 2026-12-24）",
		"発注の期限":   "行事の日までに届く最後の入荷の日から、入荷までの日数をさかのぼった日",
		"足りない見込み": "要る数 − その入荷までに残る在庫の見込み − 発注済みの数",
		"要る数":     "その入荷から次の入荷の前の日までの、多めに売れたときの数（95% 点）",
		"行事を見る期間": "2026-12-01 〜 2026-12-28",
	} {
		if got := values(conditions, label); got != want {
			t.Errorf("%s: %q（期待は %q）", label, got, want)
		}
	}

	pool := dbtest.WithFixture(t)
	forecasts := forecastpg.NewReader(pool)
	method := func() string {
		t.Helper()
		service := chat.NewService(chat.Options{AI: &fakeAI{decision: choose("get_forecast", `{"product":"牛乳 1L"}`)},
			Sales: analyticspg.NewSales(pool), Forecasts: forecasts})
		reply, err := service.Answer(t.Context(), 1, "質問")
		if err != nil {
			t.Fatal(err)
		}
		return values(chat.ConditionsOf(reply), "方法")
	}
	if got := method(); !strings.Contains(got, "LightGBM") {
		t.Errorf("ふつうの商品の方法: %q", got)
	}
	// 予測のある牛乳を、行事の商品にする
	if _, err := pool.Exec(t.Context(), `INSERT INTO event_products (product_id, event_id, sells_before, sells_after) VALUES (101, 5, 14, 1)`); err != nil {
		t.Fatal(err)
	}
	if got, want := method(), "去年までの同じ行事の売れ方を、行事までの日数でそろえて平均"; got != want {
		t.Errorf("行事の商品の方法: %q（期待は %q）", got, want)
	}
}
