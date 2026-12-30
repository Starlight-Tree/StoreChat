package chat_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
)

// riskSales は、欠品リスクが高い組だけを、決めた一覧に差し替える（一覧の計算は analytics/postgres のテスト）。
type riskSales struct {
	*analyticspg.Sales
	items []analytics.StockoutItem
	err   error
}

func (s *riskSales) StockoutRisks(_ context.Context, store *int) (analytics.StockoutRiskReport, error) {
	report := analytics.StockoutRiskReport{AsOf: eventDay("2026-11-30")}
	for _, item := range s.items {
		if store == nil || item.StoreID == *store {
			report.Items = append(report.Items, item)
		}
	}
	return report, s.err
}

func riskOf(store int, name, product string, lost int, reason analytics.StockoutReason, orderBy string) analytics.StockoutItem {
	return analytics.StockoutItem{ReorderRow: analytics.ReorderRow{StoreID: store, StoreName: name, ProductName: product, LostSales: lost,
		NextOrderableDelivery: eventDay(orderBy).AddDate(0, 0, 1)}, Category: "日用品", Reason: reason, OrderBy: eventDay(orderBy)}
}

func withRisks(t *testing.T, items ...analytics.StockoutItem) *riskSales {
	t.Helper()
	return &riskSales{Sales: analyticspg.NewSales(dbtest.WithFixture(t)), items: items}
}

// 新宿店が 1 件（機会ロスはいちばん大きい）、渋谷店が 3 件
func someRisks() []analytics.StockoutItem {
	return []analytics.StockoutItem{
		riskOf(1, "新宿店", "歯ブラシ", 12360, analytics.MissedDelivery, "2026-12-02"),
		riskOf(2, "渋谷店", "絆創膏", 500, analytics.SellingFast, "2026-12-01"),
		riskOf(2, "渋谷店", "スポンジ", 300, analytics.LittleMargin, "2026-12-01"),
		riskOf(2, "渋谷店", "乾電池", 0, analytics.LittleMargin, "2026-12-03"),
	}
}

func askRisks(t *testing.T, ctx context.Context, sales chat.Sales, question, input string) chat.Reply {
	t.Helper()
	service := chat.NewService(chat.Options{AI: &fakeAI{decision: choose("get_stockout_risk", input)}, Sales: sales})
	reply, err := service.Answer(ctx, 1, question)
	if err != nil {
		t.Fatal(err)
	}
	return reply
}

// T-686: 商品・理由・店舗・期限の、結論の文。数はアプリが数え、店舗の名前が入る。1 店舗だけのときの「どの店舗に多い？」には、商品を答える
// （docs/adr/0081-ask-about-stockout-risk.md）
func TestStockoutRiskHeadlines(t *testing.T) {
	headquarters := t.Context()
	manager := access.Limit(headquarters, access.Store{ID: 1, Name: "新宿店"})
	all := someRisks()
	for _, c := range []struct {
		name          string
		ctx           context.Context
		items         []analytics.StockoutItem
		input         string
		view          analytics.StockoutView
		count         int
		store, answer string
	}{
		{"商品", headquarters, all, `{"view":"products","store":""}`, analytics.ByProduct, 4, "",
			"欠品リスクが高い商品は 4 件です。機会ロスがいちばん大きい見込みなのは、新宿店の歯ブラシです。"},
		{"商品（店舗を指定）", headquarters, all, `{"view":"products","store":"渋谷"}`, analytics.ByProduct, 3, "渋谷店",
			"渋谷店の、欠品リスクが高い商品は 3 件です。機会ロスがいちばん大きい見込みなのは、絆創膏です。"},
		{"商品（予測どおりなら足りる）", headquarters, all[3:], `{"view":"products","store":""}`, analytics.ByProduct, 1, "",
			"欠品リスクが高い商品は 1 件です。"},
		{"理由", headquarters, all, `{"view":"reasons","store":""}`, analytics.ByReason, 4, "",
			"機会ロスの大きい 3 件のうち、1 件は、届くはずの入荷がありませんでした。1 件は、いつもより速く売れています。1 件は、次回発注の入荷まで、在庫に余裕がありません。" +
				"欠品リスクが高い 4 件のうち、1 件は、届くはずの入荷がありませんでした。1 件は、いつもより速く売れています。残りの 2 件は、次回発注の入荷まで、在庫に余裕がありません。"},
		{"理由（1 つだけ）", headquarters, all[2:], `{"view":"reasons","store":""}`, analytics.ByReason, 2, "",
			"欠品リスクが高い 2 件は、次回発注の入荷まで、在庫に余裕がありません。"},
		{"理由（店長）", manager, all, `{"view":"reasons","store":""}`, analytics.ByReason, 1, "新宿店",
			"新宿店の、欠品リスクが高い 1 件は、届くはずの入荷がありませんでした。"},
		{"店舗", headquarters, all, `{"view":"stores","store":""}`, analytics.ByStore, 4, "",
			"欠品リスクが高い商品がいちばん多いのは、渋谷店の 3 件です。機会ロスは、新宿店の 12,360 円がいちばん大きい見込みです。"},
		{"店舗（件数も機会ロスも同じ店舗）", headquarters, all[1:], `{"view":"stores","store":""}`, analytics.ByStore, 3, "",
			"欠品リスクが高い商品がいちばん多いのは、渋谷店の 3 件です。"},
		{"店舗（店長には商品）", manager, all, `{"view":"stores","store":""}`, analytics.ByProduct, 1, "新宿店",
			"新宿店の、欠品リスクが高い商品は 1 件です。機会ロスがいちばん大きい見込みなのは、歯ブラシです。"},
		{"期限", headquarters, all, `{"view":"deadlines","store":""}`, analytics.ByDeadline, 4, "",
			"欠品リスクが高い商品のうち、発注の期限がいちばん早いのは 12/1 の 2 件です。ほかは、12/2 が 1 件、12/3 が 1 件です。"},
		{"期限（1 日だけ）", headquarters, all[:1], `{"view":"deadlines","store":""}`, analytics.ByDeadline, 1, "",
			"欠品リスクが高い 1 件の発注の期限は、12/2 です。"},
	} {
		t.Run(c.name, func(t *testing.T) {
			sales := withRisks(t, c.items...)
			if own, limited := access.Limited(c.ctx); limited { // 店長には、集計が担当の店舗だけを返す
				sales.items = slices.DeleteFunc(slices.Clone(sales.items), func(item analytics.StockoutItem) bool { return item.StoreID != own.ID })
			}
			reply := askRisks(t, c.ctx, sales, "質問", c.input)
			report, ok := reply.Report.(analytics.StockoutRiskReport)
			if reply.Outcome != chat.Answered || reply.Message != c.answer {
				t.Errorf("%s\n得た: %q\n期待: %q", reply.Outcome, reply.Message, c.answer)
			}
			if !ok || report.View != c.view || len(report.Items) != c.count || report.StoreName != c.store {
				t.Errorf("中身: %+v", reply.Report)
			}
		})
	}
}

// T-714: 「なぜ？」は、機会ロスの大きい 3 件の理由を先に言い、続けて全体の内訳を言う。全体が 3 件以下なら、全体だけ（docs/adr/0084-verified-questions.md）
func TestStockoutReasonsStartWithTheTopThree(t *testing.T) {
	missed := func(lost int) analytics.StockoutItem {
		return riskOf(2, "渋谷店", "歯ブラシ", lost, analytics.MissedDelivery, "2026-12-02")
	}
	little := func(lost int) analytics.StockoutItem {
		return riskOf(2, "渋谷店", "乾電池", lost, analytics.LittleMargin, "2026-12-02")
	}
	fast := riskOf(2, "渋谷店", "絆創膏", 50, analytics.SellingFast, "2026-12-01")
	for _, c := range []struct {
		name   string
		items  []analytics.StockoutItem
		store  string
		answer string
	}{
		{"上の 3 件の理由が 2 つ", []analytics.StockoutItem{missed(900), little(800), missed(700), little(600), fast}, "",
			"機会ロスの大きい 3 件のうち、2 件は、届くはずの入荷がありませんでした。1 件は、次回発注の入荷まで、在庫に余裕がありません。" +
				"欠品リスクが高い 5 件のうち、2 件は、届くはずの入荷がありませんでした。1 件は、いつもより速く売れています。残りの 2 件は、次回発注の入荷まで、在庫に余裕がありません。"},
		{"上の 3 件の理由が同じ", []analytics.StockoutItem{missed(900), missed(800), missed(700), little(600)}, "",
			"機会ロスの大きい 3 件は、届くはずの入荷がありませんでした。" +
				"欠品リスクが高い 4 件のうち、3 件は、届くはずの入荷がありませんでした。残りの 1 件は、次回発注の入荷まで、在庫に余裕がありません。"},
		{"全部が同じ理由", []analytics.StockoutItem{missed(900), missed(800), missed(700), missed(600)}, "", "欠品リスクが高い 4 件は、届くはずの入荷がありませんでした。"},
		{"3 件だけ", []analytics.StockoutItem{missed(900), little(800), missed(700)}, "",
			"欠品リスクが高い 3 件のうち、2 件は、届くはずの入荷がありませんでした。残りの 1 件は、次回発注の入荷まで、在庫に余裕がありません。"},
		{"店舗を指定", []analytics.StockoutItem{missed(900), missed(800), missed(700), little(600)}, "渋谷店",
			"渋谷店の、機会ロスの大きい 3 件は、届くはずの入荷がありませんでした。" +
				"欠品リスクが高い 4 件のうち、3 件は、届くはずの入荷がありませんでした。残りの 1 件は、次回発注の入荷まで、在庫に余裕がありません。"},
	} {
		if reply := askRisks(t, t.Context(), withRisks(t, c.items...), "質問", `{"view":"reasons","store":"`+c.store+`"}`); reply.Message != c.answer {
			t.Errorf("%s\n得た: %s\n期待: %s", c.name, reply.Message, c.answer)
		}
	}
}

// T-687: 高の組が無い・そろわない・店舗が無いときは、数字を出さない。地域・カテゴリ・商品の名指しと、ほかの店舗は断る（ADR-0021）
func TestStockoutRiskRefusals(t *testing.T) {
	headquarters := t.Context()
	manager := access.Limit(headquarters, access.Store{ID: 1, Name: "新宿店"})
	const products = `{"view":"products","store":""}`
	for _, c := range []struct {
		name            string
		ctx             context.Context
		err             error
		question, input string
		outcome         chat.Outcome
		message         string
	}{
		{"そろっていない", headquarters, analytics.ErrNoOutlook, "欠品リスクが高い商品は？", products, chat.RefusedNoData, "欠品リスクを出せません。在庫と予測が、まだそろっていません。"},
		{"ない店舗", headquarters, nil, "欠品リスクが高い商品は？", `{"view":"products","store":"存在しない店"}`, chat.RefusedNoData, "その名前の店舗は見つかりません。"},
		{"一覧にない view", headquarters, nil, "欠品リスクが高い商品は？", `{"view":"weather","store":""}`, chat.RefusedOutOfScope, "その集計は、まだできません。"},
		{"一覧にない引数", headquarters, nil, "欠品リスクが高い商品は？", `{"view":"products","store":"","sql":"x"}`, chat.RefusedOutOfScope, "その集計は、まだできません。"},
		{"AI が店舗を落とした", headquarters, nil, "渋谷店で欠品リスクが高い商品は？", products, chat.RefusedOutOfScope, namedRefusal},
		{"地域", headquarters, nil, "関東で欠品リスクが高い商品は？", products, chat.RefusedOutOfScope, namedRefusal},
		{"カテゴリ", headquarters, nil, "欠品リスクが高い飲料は？", products, chat.RefusedOutOfScope, namedRefusal},
		{"商品", headquarters, nil, "緑茶 500mlが切れそうなのはなぜ？", `{"view":"reasons","store":""}`, chat.RefusedOutOfScope, "欠品リスクは、商品の名前では絞れません。"},
		{"店長に、ほかの店舗", manager, access.ErrForbidden, "欠品リスクが高い商品は？", `{"view":"products","store":"渋谷店"}`, chat.RefusedOutOfScope, "見られるのは、担当の店舗のデータだけです。"},
	} {
		t.Run(c.name, func(t *testing.T) {
			sales := withRisks(t, someRisks()...)
			sales.err = c.err
			reply := askRisks(t, c.ctx, sales, c.question, c.input)
			if reply.Outcome != c.outcome || !strings.HasPrefix(reply.Message, c.message) || reply.Report != nil {
				t.Errorf("得た: %s %q %+v", reply.Outcome, reply.Message, reply.Report)
			}
		})
	}
	for input, want := range map[string]string{products: "欠品リスクが高い商品は、ありません。", `{"view":"reasons","store":"渋谷店"}`: "渋谷店の、欠品リスクが高い商品は、ありません。"} {
		if reply := askRisks(t, headquarters, withRisks(t), "質問", input); reply.Outcome != chat.RefusedNoData || reply.Message != want {
			t.Errorf("高の組が無い: %s %q（期待は %q）", reply.Outcome, reply.Message, want)
		}
	}
}

// T-688: 「どう計算した？」に、対象・理由の分け方・期限の決め方を答える。案内と、AI に渡す道具に入る
func TestStockoutRisksCanBeExplained(t *testing.T) {
	report := analytics.StockoutRiskReport{AsOf: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), View: analytics.ByReason, StoreName: "新宿店", Items: someRisks()[:1]}
	conditions := chat.ConditionsOf(chat.Reply{Outcome: chat.Answered, Report: report})
	for _, want := range []chat.Condition{
		{Label: "対象", Value: "次回発注の入荷の前の日までに、在庫が 0 になる確率が 50% 以上の、店舗と商品の組"},
		{Label: "絞り込み", Value: "新宿店"},
		{Label: "在庫の日", Value: "2026-11-30"},
		{Label: "入荷が無かった", Value: "直近 7 日に、届くはずの日の入荷が 0 だった発注がある"},
		{Label: "いつもより速く売れた", Value: "直近 7 日の販売数が、その前の 28 日の 1.2 倍以上（1 日あたり）"},
		{Label: "発注の期限", Value: "次回発注の入荷の日から、入荷までの日数をさかのぼった日"},
	} {
		if !slices.Contains(conditions, want) {
			t.Errorf("%+v が無い: %+v", want, conditions)
		}
	}
	if !slices.ContainsFunc(chat.Tools(), func(tool chat.ToolDefinition) bool { return tool.Name == "get_stockout_risk" }) {
		t.Error("AI に渡す道具に、get_stockout_risk が無い")
	}
}

// T-705: 答えの文・計算の条件・断りの文・A3 のレポートは、「欠品リスク」「機会ロス」で書き、前の言葉（切れるおそれ・失う売上）を出さない。
// 計算の条件に、機会ロスの式が出る（docs/adr/0083-stockout-wording.md）
// T-777: 在庫の数の前の名前（今の在庫・不足の目安など）と「入庫」も出さない
func TestStockoutAnswersUseTheNewWords(t *testing.T) {
	var texts []string
	say := func(sales *riskSales, question, input string) chat.Reply {
		t.Helper()
		reply := askRisks(t, t.Context(), sales, question, input)
		texts = append(texts, reply.Message)
		return reply
	}
	for _, view := range []string{"products", "reasons", "stores", "deadlines"} {
		input := `{"view":"` + view + `","store":""}`
		if reply := say(withRisks(t, someRisks()...), "質問", input); reply.Outcome != chat.Answered || !strings.Contains(reply.Message, "欠品リスクが高い") {
			t.Errorf("%s: %s %q", view, reply.Outcome, reply.Message)
		}
	}
	const products = `{"view":"products","store":""}`
	notReady := withRisks(t)
	notReady.err = analytics.ErrNoOutlook
	say(notReady, "質問", products)
	say(withRisks(t), "質問", products)
	say(withRisks(t, someRisks()...), "緑茶 500mlが切れそうなのはなぜ？", `{"view":"reasons","store":""}`)

	conditions := chat.ConditionsOf(chat.Reply{Outcome: chat.Answered, Report: analytics.StockoutRiskReport{AsOf: eventDay("2026-11-30"), View: analytics.ByProduct, Items: someRisks()}})
	if want := (chat.Condition{Label: "機会ロス", Value: "欠品で売れなくなる見込みの売上。足りない見込みの数 × 基準価格"}); !slices.Contains(conditions, want) {
		t.Errorf("%+v が無い: %+v", want, conditions)
	}
	w := newPaperWorld(t, stockAndDeliveries, 100)
	w.answered(t, w.user, "在庫の回転率を見る（2026 年 11 月）", stockInNov)
	texts = append(texts, fmt.Sprintf("%+v", conditions), fmt.Sprintf("%+v", w.paper(t, context.Background(), 1)))
	for _, text := range texts {
		if strings.Contains(text, "切れるおそれ") || strings.Contains(text, "失う売上") {
			t.Errorf("前の言葉が残っています: %s", text)
		}
		// T-777: 在庫の数の名前は、短い形（2026-12-30 に替えた）
		for _, word := range []string{"今の在庫", "不足の目安", "次に発注できる", "機会ロスの見込み", "入庫"} {
			if strings.Contains(text, word) {
				t.Errorf("前の名前「%s」が残っています: %s", word, text)
			}
		}
	}
}
