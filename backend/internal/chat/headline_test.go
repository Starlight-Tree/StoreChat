package chat_test

import (
	"context"
	"testing"

	"storechat/internal/analytics"
	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
)

// totalSales は、売上の集計だけを、決めた結果に差し替える（集計は analytics/postgres のテスト）。
type totalSales struct {
	*analyticspg.Sales
	result analytics.Result
}

func (s totalSales) Total(context.Context, analytics.Query) (analytics.Result, error) {
	return s.result, nil
}

// compared は、2026-11 を、前年の同じ月と比べた行。before が負なら、比べる相手のデータがない。
func compared(name string, now, before int64) analytics.Row {
	row := analytics.Row{StoreName: name, CategoryName: name, SalesAmount: now}
	if before >= 0 {
		row.CompareAmount = &before
	}
	if before > 0 {
		ratio := float64(now) / float64(before)
		row.Ratio = &ratio
	}
	return row
}

func novemberSales(dimension analytics.Dimension, rows ...analytics.Row) analytics.Result {
	return analytics.Result{GroupBy: guideDimensions(dimension), From: *date("2026-11-01"), To: *date("2026-11-30"), Rows: rows,
		Compare: analytics.PreviousYear, CompareFrom: *date("2025-11-01"), CompareTo: *date("2025-11-30")}
}

// T-713: 比べた売上は、いちばん減った（全体が増えていれば、いちばん増えた）行と、その差と率を先に言う。店舗 1 つなら、売上と差を言う
// （docs/adr/0084-verified-questions.md）
func TestComparedSalesLeadWithTheConclusion(t *testing.T) {
	sales := analyticspg.NewSales(dbtest.WithFixture(t))
	shinjukuRow, shibuyaRow := compared("新宿店", 20_000_000, 19_900_000), compared("渋谷店", 13_610_000, 14_490_000)
	hour := compared("", 900_000, 1_000_000)
	hour.Hour = 18
	october := novemberSales(analytics.Store, compared("新宿店", 900, 1400), compared("渋谷店", 1800, 1200))
	october.Compare = analytics.PreviousMonth
	partial := novemberSales(analytics.Store, shibuyaRow)
	partial.To, partial.CompareTo = *date("2026-11-20"), *date("2025-11-20")
	weeks := novemberSales(analytics.Store, shibuyaRow)
	weeks.From, weeks.To, weeks.CompareFrom, weeks.CompareTo = *date("2026-11-03"), *date("2026-11-16"), *date("2025-11-03"), *date("2025-11-16")
	two := novemberSales(analytics.Store, shinjukuRow, shibuyaRow)
	two.GroupBy = guideDimensions(analytics.Store, analytics.Category)
	filtered := novemberSales(analytics.Store, compared("新宿店", 80_000, 100_000), compared("渋谷店", 50_000, 40_000))
	filtered.Filter = &analytics.ProductFilter{Products: []analytics.Entity{{ID: 101, Name: "牛乳 1L"}}}
	filteredOne := novemberSales(analytics.Store, compared("渋谷店", 80_000, 100_000))
	filteredOne.Filter = filtered.Filter
	plain := novemberSales(analytics.Store, shinjukuRow, shibuyaRow)
	plain.Compare = ""

	for _, c := range []struct {
		name    string
		store   string
		result  analytics.Result
		message string
	}{
		{"全体が減った", "", novemberSales(analytics.Store, shinjukuRow, shibuyaRow), "いちばん減ったのは、渋谷店（-88 万円、-6.1%）です。店舗別の売上と、前年同月比です。"},
		{"全体が増えた", "", novemberSales(analytics.Store, compared("新宿店", 20_000_000, 18_000_000), shibuyaRow), "いちばん増えたのは、新宿店（+200 万円、+11.1%）です。店舗別の売上と、前年同月比です。"},
		{"前の月と、1 万円に届かない", "", october, "いちばん増えたのは、渋谷店（+600 円、+50.0%）です。店舗別の売上と、前月比です。"},
		{"時間帯", "", novemberSales(analytics.Hour, hour, compared("", 100, 100)), "いちばん減ったのは、18 時（-10 万円、-10.0%）です。時間帯別の売上と、前年同月比です。"},
		{"全体が変わらない", "", novemberSales(analytics.Store, compared("新宿店", 100, 200), compared("渋谷店", 200, 100)), "店舗別の売上と、前年同月比です。"},
		{"比べる相手のデータがない", "", novemberSales(analytics.Store, compared("新宿店", 100, -1), compared("渋谷店", 200, -1)), "店舗別の売上と、前年同月比です。"},
		{"比べられない行は、数えない", "", novemberSales(analytics.Store, compared("新宿店", 90_000_000, -1), shibuyaRow, compared("池袋店", 10_000, 10_000)), "いちばん減ったのは、渋谷店（-88 万円、-6.1%）です。店舗別の売上と、前年同月比です。"},
		{"前が 0 円なら、率は書かない", "", novemberSales(analytics.Store, compared("新宿店", 300_000, 0), compared("渋谷店", 100, 100)), "いちばん増えたのは、新宿店（+30 万円）です。店舗別の売上と、前年同月比です。"},
		{"切り口が 2 つ", "", two, "店舗別・カテゴリ別の売上と、前年同月比です。"},
		{"比べない", "", plain, "店舗別の売上です。"},
		{"行がない", "", novemberSales(analytics.Store), "店舗別の売上と、前年同月比です。"},
		{"商品で絞った", "", filtered, "いちばん減ったのは、新宿店（-2 万円、-20.0%）です。牛乳 1L の、店舗別の売上と、前年同月比です。"},
		{"店舗で絞った", "渋谷店", novemberSales(analytics.Category, compared("菓子", 1_380_000, 1_500_000), compared("飲料", 500, 500)), "渋谷店で、いちばん減ったのは、菓子（-12 万円、-8.0%）です。カテゴリ別の売上と、前年同月比です。"},
		{"店舗で絞って、変わらない", "渋谷店", novemberSales(analytics.Category, compared("菓子", 100, 100), compared("飲料", 500, 500)), "渋谷店の、カテゴリ別の売上と、前年同月比です。"},
		{"店舗 1 つ", "渋谷店", novemberSales(analytics.Store, shibuyaRow), "渋谷店の2026年11月の売上は 1,361 万円で、前年の同じ月より 88 万円（6.1%）減りました。"},
		{"店舗 1 つ、増えた", "", novemberSales(analytics.Store, compared("新宿店", 21_000_000, 20_000_000)), "新宿店の2026年11月の売上は 2,100 万円で、前年の同じ月より 100 万円（5.0%）増えました。"},
		{"店舗 1 つ、ほぼ同じ", "渋谷店", novemberSales(analytics.Store, compared("渋谷店", 10_010_000, 10_000_000)), "渋谷店の2026年11月の売上は 1,001 万円で、前年の同じ月とほぼ同じです（+0.1%）。"},
		{"店舗 1 つ、前が 0 円", "渋谷店", novemberSales(analytics.Store, compared("渋谷店", 300_000, 0)), "渋谷店の2026年11月の売上は 30 万円で、前年の同じ月より 30 万円増えました。"},
		{"店舗 1 つ、比べる相手のデータがない", "渋谷店", novemberSales(analytics.Store, compared("渋谷店", 300_000, -1)), "渋谷店の売上と、前年同月比です。"},
		{"店舗 1 つ、月の途中まで", "渋谷店", partial, "渋谷店の2026年11月の売上（20 日まで）は 1,361 万円で、前年の同じ期間より 88 万円（6.1%）減りました。"},
		{"店舗 1 つ、月の一部", "渋谷店", weeks, "渋谷店の 2026-11-03 〜 2026-11-16 の売上は 1,361 万円で、前年の同じ期間より 88 万円（6.1%）減りました。"},
		{"店舗 1 つで、商品で絞った", "渋谷店", filteredOne, "渋谷店の牛乳 1L の2026年11月の売上は 8 万円で、前年の同じ月より 2 万円（20.0%）減りました。"},
	} {
		t.Run(c.name, func(t *testing.T) {
			dimension := string(c.result.GroupBy[0])
			input := `{"product":"","store":"` + c.store + `","group_by":["` + dimension + `"],"period":"none","compare":"none","from":"","to":""}`
			reply, err := chat.NewService(chat.Options{AI: &fakeAI{decision: choose("get_sales", input)}, Sales: totalSales{sales, c.result}}).Answer(t.Context(), 1, "質問")
			if err != nil || reply.Outcome != chat.Answered || reply.Message != c.message {
				t.Errorf("%s %v\n得た: %s\n期待: %s", reply.Outcome, err, reply.Message, c.message)
			}
		})
	}
}

// T-718: 売れ筋の期間が、ちょうど 1 か月なら「2026年11月の」と書く。違えば、日付で書く
func TestRankingSaysTheMonth(t *testing.T) {
	sales := analyticspg.NewSales(dbtest.WithFixture(t))
	for input, want := range map[string]string{
		`{"store":"","period":"none","n":10,"from":"","to":""}`:                     "2026年11月の、売れ筋と死に筋の商品です。",
		`{"store":"","period":"last_month","n":10,"from":"","to":""}`:               "2026年10月の、売れ筋と死に筋の商品です。",
		`{"store":"","period":"none","n":10,"from":"2026-09-01","to":"2026-10-31"}`: "2026-09-01 〜 2026-10-31 の売れ筋と死に筋の商品です。",
		`{"store":"","period":"last_4_weeks","n":10,"from":"","to":""}`:             "2026-11-03 〜 2026-11-30 の売れ筋と死に筋の商品です。",
		`{"store":"渋谷店","period":"last_4_weeks","n":10,"from":"","to":""}`:          "渋谷店の 2026-11-03 〜 2026-11-30 の売れ筋と死に筋の商品です。",
	} {
		if reply := answer(t, &fakeAI{decision: choose("get_ranking", input)}, sales); reply.Message != want {
			t.Errorf("%s: %q（期待は %q）", input, reply.Message, want)
		}
	}
}
