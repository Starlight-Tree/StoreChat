package chat_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/access"
	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	forecastpg "storechat/internal/forecast/postgres"
	"storechat/internal/usage"
	usagepg "storechat/internal/usage/postgres"
)

// A3 のレポート（docs/adr/0059-a3-report.md）。会話に残った答えの条件で集計し直して、紙の部品を作る。

const paperConversation = "6f0c2a4e-3b1d-4c8e-9a7f-5e2d1c0b3a91"

type paperWorld struct {
	pool    *pgxpool.Pool
	ledger  *usagepg.Ledger
	service *chat.Service
	user    int
}

// newPaperWorld は、既知のデータに extra の SQL を足した DB と、表示名が「paper」の人を作る。
func newPaperWorld(t *testing.T, extra string, guideLimit int) paperWorld {
	t.Helper()
	pool := dbtest.WithFixture(t)
	ctx := context.Background()
	if extra != "" {
		if _, err := pool.Exec(ctx, extra); err != nil {
			t.Fatal(err)
		}
	}
	var user int
	if err := pool.QueryRow(ctx, "INSERT INTO users (email, sign_in) VALUES ('paper@example.com', 'password') RETURNING user_id").Scan(&user); err != nil {
		t.Fatal(err)
	}
	ledger := usagepg.NewLedger(pool, usage.DefaultLimits(), time.Now).WithGuideLimit(guideLimit)
	service := chat.NewService(chat.Options{AI: &fakeAI{}, Sales: analyticspg.NewSales(pool), Forecasts: forecastpg.NewReader(pool),
		Usage: ledger, Memory: ledger})
	return paperWorld{pool: pool, ledger: ledger, service: service, user: user}
}

// answered は、会話に答えを 1 つ残す（chat/http が残すのと同じ、API の返事の JSON）。result が空なら、結果のない答え。
func (w paperWorld) answered(t *testing.T, user int, question, result string) {
	t.Helper()
	reply := `{"conversation_id":"` + paperConversation + `","outcome":"answered","message":"答えです。"}`
	if result != "" {
		reply = `{"conversation_id":"` + paperConversation + `","outcome":"answered","message":"答えです。","result":` + result + `}`
	}
	_, err := w.pool.Exec(context.Background(), `INSERT INTO question_logs (user_id, asked_at, question, outcome, via, conversation_id, reply)
		VALUES ($1, now(), $2, 'answered', 'guide', $3, $4)`, user, question, paperConversation, reply)
	if err != nil {
		t.Fatal(err)
	}
}

const (
	salesByStore = `{"kind":"sales","metric":"sales_amount","group_by":["store"],"period":{"from":"2026-09-01","to":"2026-11-30"},"rows":[]}`
	rankingTop   = `{"kind":"ranking","period":{"from":"2026-09-01","to":"2026-11-30"},"top":[{"product_id":101,"product_name":"牛乳 1L","sales_amount":0},{"product_id":102,"product_name":"緑茶 500ml","sales_amount":0}],"bottom":[]}`
	spendInNov   = `{"kind":"spend","month":"2026-11","rows":[]}`
	repeatInNov  = `{"kind":"repeat","month":"2026-11","rows":[]}`
	stockInNov   = `{"kind":"inventory","month":"2026-11","rows":[]}`
	calculation  = `{"kind":"calculation","conditions":[],"data_period":{"from":"2026-08-31","to":"2026-11-30"}}`
)

func (w paperWorld) paper(t *testing.T, ctx context.Context, answer int) chat.Paper {
	t.Helper()
	paper, err := w.service.Paper(ctx, w.user, chat.PaperRequest{Conversation: paperConversation, Answer: answer})
	if err != nil {
		t.Fatal(err)
	}
	return paper
}

func fact(paper chat.Paper, term string) string {
	for _, f := range paper.Facts {
		if f.Term == term {
			return f.Text
		}
	}
	return "（なし）"
}

func section(paper chat.Paper, prefix string) (chat.PaperSection, bool) {
	for _, s := range paper.Analysis {
		if strings.HasPrefix(s.Title, prefix) {
			return s, true
		}
	}
	return chat.PaperSection{}, false
}

func sectionFact(s chat.PaperSection, term string) string {
	for _, f := range s.Facts {
		if f.Term == term {
			return f.Text
		}
	}
	return "（なし）"
}

func expectRows(t *testing.T, name string, table chat.PaperTable, want [][]string) {
	t.Helper()
	if len(table.Rows) != len(want) {
		t.Fatalf("%s の行の数 = %d（%d のはず）: %v", name, len(table.Rows), len(want), table.Rows)
	}
	for i := range want {
		if strings.Join(table.Rows[i], "|") != strings.Join(want[i], "|") {
			t.Errorf("%s の %d 行目 = %v（%v のはず）", name, i+1, table.Rows[i], want[i])
		}
	}
}

// T-426: 売上の答え（ランキングを含む）の紙に、題・条件・要点の 1 行・グラフ・表（上位 10 行まで）・根拠が入る。値は、同じ条件の集計と一致する
func TestPaperOfSalesHasTheHeaderSummaryChartTableAndBasis(t *testing.T) {
	w := newPaperWorld(t, "", 100)
	w.answered(t, w.user, "売上を、店舗別に見る（直近 3 か月）", salesByStore)
	w.answered(t, w.user, "売れ筋・死に筋を見る（直近 3 か月・上位 2 件）", rankingTop)
	ctx := context.Background()

	paper := w.paper(t, ctx, 1)
	if paper.Title != "売上を、店舗別に見る（直近 3 か月）" {
		t.Errorf("題 = %q", paper.Title)
	}
	for term, want := range map[string]string{
		"期間": "2026-09-01 〜 2026-11-30", "店舗": "全店舗", "カテゴリ": "すべて", "データの最終日": "2026-11-30", "作った人": "paper",
	} {
		if got := fact(paper, term); got != want {
			t.Errorf("%s = %q（%q のはず）", term, got, want)
		}
	}
	if fact(paper, "作成日") == "（なし）" {
		t.Error("作成日がない")
	}
	// 9〜11 月: 新宿店 2,600 + 1,400 + 900 = 4,900、渋谷店 1,000 + 1,200 + 1,800 = 4,000
	if !strings.Contains(paper.Summary, "8,900 円") {
		t.Errorf("要点に、期間の売上の合計 8,900 円がない: %q", paper.Summary)
	}
	expectRows(t, "結果の表", paper.Table, [][]string{{"新宿店", "4,900"}, {"渋谷店", "4,000"}})
	if paper.Chart == nil || paper.Chart.Type != chat.ChartBar || strings.Join(paper.Chart.Labels, "|") != "新宿店|渋谷店" {
		t.Errorf("グラフ = %+v", paper.Chart)
	}
	if !strings.Contains(paper.Basis, "売上額の合計") || !strings.Contains(paper.Basis, "2026-09-01 〜 2026-11-30") {
		t.Errorf("根拠 = %q", paper.Basis)
	}
	if paper.Note != "データはすべて架空のサンプルです。" {
		t.Errorf("注記 = %q", paper.Note)
	}

	ranking := w.paper(t, ctx, 2)
	// 9〜11 月: 牛乳 2,000 + 1,000 + 1,400 + 600 + 1,800 = 6,800、緑茶 600 + 1,200 + 300 = 2,100
	// 多い順と少ない順を、5 件ずつまで
	expectRows(t, "売れ筋の表", ranking.Table, [][]string{
		{"多い順 1", "牛乳 1L", "6,800"}, {"多い順 2", "緑茶 500ml", "2,100"}, {"少ない順 1", "緑茶 500ml", "2,100"}, {"少ない順 2", "牛乳 1L", "6,800"}})
	if !strings.Contains(ranking.Summary, "牛乳 1L") {
		t.Errorf("要点に、いちばん売れた商品がない: %q", ranking.Summary)
	}
}

// 前の年の 9〜11 月: 新宿店 1,000（牛乳）、渋谷店 500（緑茶）
const lastYear = `
	INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES
	  ('2025-09-01', 1, false, false), ('2025-10-15', 3, false, false);
	INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES
	  ('2025-09-01', 1, 101, 5, 200, 1000),
	  ('2025-10-15', 2, 102, 2, 250, 500);`

// T-427: 売上の答えの紙の中の欄に、前年の同じ期間との差と、店舗別・カテゴリ別の内訳（前年との差の大きい順に 5 つ）が入る
func TestPaperOfSalesComparesWithTheSamePeriodLastYear(t *testing.T) {
	w := newPaperWorld(t, lastYear, 100)
	w.answered(t, w.user, "売上を、店舗別に見る（直近 3 か月）", salesByStore)
	paper := w.paper(t, context.Background(), 1)

	diff, ok := section(paper, "前年の同じ期間との差")
	if !ok {
		t.Fatalf("前年の同じ期間との差がない: %+v", paper.Analysis)
	}
	for term, want := range map[string]string{"今期": "8,900 円", "前年": "1,500 円", "差": "+7,400 円（+493.3%）"} {
		if got := sectionFact(diff, term); got != want {
			t.Errorf("%s = %q（%q のはず）", term, got, want)
		}
	}
	stores, ok := section(paper, "店舗別の内訳")
	if !ok {
		t.Fatal("店舗別の内訳がない")
	}
	expectRows(t, "店舗別の内訳", stores.Table, [][]string{{"新宿店", "4,900", "1,000", "+3,900"}, {"渋谷店", "4,000", "500", "+3,500"}})
	categories, ok := section(paper, "カテゴリ別の内訳")
	if !ok {
		t.Fatal("カテゴリ別の内訳がない")
	}
	expectRows(t, "カテゴリ別の内訳", categories.Table, [][]string{{"飲料", "8,900", "1,500", "+7,400"}})
}

// T-427: 前年の同じ期間が、データがある期間の外なら、差は出さずに、わけを書く
func TestPaperWithoutLastYearSaysWhy(t *testing.T) {
	w := newPaperWorld(t, "", 100)
	w.answered(t, w.user, "売上を、店舗別に見る（直近 3 か月）", salesByStore)
	paper := w.paper(t, context.Background(), 1)
	diff, ok := section(paper, "前年の同じ期間との差")
	if !ok || len(diff.Facts) != 0 || !strings.Contains(diff.Note, "データがある期間の外") {
		t.Errorf("前年の同じ期間との差 = %+v", diff)
	}
}

// T-428: 客単価・リピートの答えの紙の中の欄に、前年の同じ月との差と、店舗別の内訳が入る
func TestPaperOfSpendComparesWithTheSameMonthLastYear(t *testing.T) {
	// 11 月の売上は 新宿店 900・渋谷店 1,800。前の年の 11 月は 新宿店 1,000・渋谷店 600
	w := newPaperWorld(t, `
		INSERT INTO calendar_days (day_date, day_of_week, is_holiday, is_long_holiday) VALUES ('2025-11-30', 7, false, false);
		INSERT INTO sales_daily (day_date, store_id, product_id, units, price, sales_amount) VALUES
		  ('2025-11-30', 1, 101, 5, 200, 1000), ('2025-11-30', 2, 101, 3, 200, 600);
		INSERT INTO store_daily (day_date, store_id, customers) VALUES
		  ('2026-11-30', 1, 3), ('2026-11-30', 2, 4), ('2025-11-30', 1, 4), ('2025-11-30', 2, 2);`, 100)
	w.answered(t, w.user, "客単価を見る（2026 年 11 月）", spendInNov)
	w.answered(t, w.user, "リピート率を見る（2026 年 11 月）", repeatInNov)
	ctx := context.Background()

	paper := w.paper(t, ctx, 1)
	diff, ok := section(paper, "前年の同じ月との差")
	if !ok {
		t.Fatalf("前年の同じ月との差がない: %+v", paper.Analysis)
	}
	// 客単価は、全店舗の売上 ÷ 全店舗の客数。今月 2,700 ÷ 7 = 386、前年 1,600 ÷ 6 = 267
	for term, want := range map[string]string{"今月": "386 円", "前年の同じ月": "267 円", "差": "+119 円（+44.6%）"} {
		if got := sectionFact(diff, term); got != want {
			t.Errorf("%s = %q（%q のはず）", term, got, want)
		}
	}
	stores, ok := section(paper, "店舗別の内訳")
	if !ok {
		t.Fatal("店舗別の内訳がない")
	}
	// 新宿店 300 ← 250（+50）、渋谷店 450 ← 300（+150）。差の大きい順
	expectRows(t, "店舗別の内訳", stores.Table, [][]string{{"渋谷店", "450", "300", "+150"}, {"新宿店", "300", "250", "+50"}})

	repeat := w.paper(t, ctx, 2)
	if _, ok := section(repeat, "前年の同じ月との差"); !ok {
		t.Errorf("リピートの紙にも、前年の同じ月との差の欄があるはず: %+v", repeat.Analysis)
	}
}

// 在庫の最後の日（2026-11-30。月曜）の在庫と入庫の予定。新宿店の牛乳が 12-02 に切れる見込み（analytics/postgres の T-401 と同じ形）
const stockAndDeliveries = `
	INSERT INTO delivery_schedules (store_id, category_id, day_of_week) VALUES (1, 1, 1), (1, 1, 4), (2, 1, 2), (2, 1, 5);
	INSERT INTO inventory_daily (day_date, store_id, product_id, stock_end, received, stocked_out) VALUES
	  ('2026-11-30', 1, 101, 3, 0, false), ('2026-11-30', 1, 102, 50, 0, false), ('2026-11-30', 2, 101, 1, 0, false);`

// T-429: 在庫・欠品・予測・予測の精度の答えの紙の中の欄に、欠品の見込み（不足の多い順に 5 つ）と発注点（失う売上の多い順に 5 つ。列に失う売上の見込み）が入る
func TestPaperOfStockListsTheOutlookAndReorderPoints(t *testing.T) {
	w := newPaperWorld(t, stockAndDeliveries, 100)
	w.answered(t, w.user, "在庫の回転率を見る（2026 年 11 月）", stockInNov)
	paper := w.paper(t, context.Background(), 1)

	outlook, ok := section(paper, "欠品の見込み")
	if !ok {
		t.Fatalf("欠品の見込みがない: %+v", paper.Analysis)
	}
	if len(outlook.Table.Rows) != 1 || outlook.Table.Rows[0][0] != "新宿店" || outlook.Table.Rows[0][1] != "牛乳 1L" {
		t.Errorf("欠品の見込みの表 = %v", outlook.Table.Rows)
	}
	reorder, ok := section(paper, "発注点")
	if !ok {
		t.Fatalf("発注点がない: %+v", paper.Analysis)
	}
	if reorder.Title != "発注点（欠品で失う売上の多い順に 5 つ）" {
		t.Errorf("発注点の題 = %q", reorder.Title)
	}
	var labels []string
	for _, column := range reorder.Table.Columns {
		labels = append(labels, column.Label)
	}
	if want := []string{"店舗", "商品", "今の在庫", "発注点", "不足の目安", "失う売上の見込み（円）"}; !slices.Equal(labels, want) {
		t.Errorf("発注点の列 = %v、期待 %v", labels, want)
	}
}

// T-429: 予測を作った日と在庫の日がそろわないときは、出せない理由が入る
func TestPaperOfStockSaysWhyWithoutTheOutlook(t *testing.T) {
	w := newPaperWorld(t, stockAndDeliveries+`UPDATE forecast_runs SET trained_until = '2026-11-29';`, 100)
	w.answered(t, w.user, "在庫の回転率を見る（2026 年 11 月）", stockInNov)
	paper := w.paper(t, context.Background(), 1)
	outlook, ok := section(paper, "欠品の見込み")
	if !ok || len(outlook.Table.Rows) != 0 || !strings.Contains(outlook.Note, "そろわない") {
		t.Errorf("欠品の見込み = %+v", outlook)
	}
}

// T-430: 店長の紙は、担当の店舗の数字だけで、店舗別の内訳は出ない
func TestManagersPaperShowsOnlyTheirStore(t *testing.T) {
	w := newPaperWorld(t, lastYear, 100)
	w.answered(t, w.user, "売上を、店舗別に見る（直近 3 か月）", salesByStore)
	manager := access.Limit(context.Background(), access.Store{ID: 1, Name: "新宿店"})
	paper := w.paper(t, manager, 1)

	if got := fact(paper, "店舗"); got != "新宿店だけ" {
		t.Errorf("店舗 = %q", got)
	}
	expectRows(t, "結果の表", paper.Table, [][]string{{"新宿店", "4,900"}})
	if _, ok := section(paper, "店舗別の内訳"); ok {
		t.Error("店長の紙に、店舗別の内訳は出さない")
	}
	diff, _ := section(paper, "前年の同じ期間との差")
	if got := sectionFact(diff, "前年"); got != "1,000 円" {
		t.Errorf("前年 = %q（新宿店だけの 1,000 円のはず）", got)
	}
	if !strings.Contains(paper.Basis, "新宿店だけ") {
		t.Errorf("根拠に、担当の店舗がない: %q", paper.Basis)
	}
}

// T-431: ほかの人の会話と、ない答えの番号は 404。計算方法の答え・対策の欄が 200 字を超える・答えの番号が 1 より小さいときは 400
func TestPaperRequestsThatCannotBeAnswered(t *testing.T) {
	w := newPaperWorld(t, "", 100)
	var other int
	if err := w.pool.QueryRow(context.Background(), "INSERT INTO users (email, sign_in) VALUES ('other@example.com', 'password') RETURNING user_id").Scan(&other); err != nil {
		t.Fatal(err)
	}
	w.answered(t, w.user, "売上を、店舗別に見る（直近 3 か月）", salesByStore)
	w.answered(t, w.user, "あいさつ", "")
	w.answered(t, w.user, "どう計算した？", calculation)
	ctx := context.Background()
	long := strings.Repeat("対", chat.MeasureMaxRunes+1)

	for name, c := range map[string]struct {
		user    int
		request chat.PaperRequest
		want    error
	}{
		"ほかの人の会話":      {other, chat.PaperRequest{Conversation: paperConversation, Answer: 1}, chat.ErrNoAnswer},
		"ない答えの番号":      {w.user, chat.PaperRequest{Conversation: paperConversation, Answer: 3}, chat.ErrNoAnswer},
		"計算方法の答え":      {w.user, chat.PaperRequest{Conversation: paperConversation, Answer: 2}, chat.ErrInvalidPaper},
		"0 番":          {w.user, chat.PaperRequest{Conversation: paperConversation, Answer: 0}, chat.ErrInvalidPaper},
		"対策が 201 字":    {w.user, chat.PaperRequest{Conversation: paperConversation, Answer: 1, Measures: chat.Measures{Action: long}}, chat.ErrInvalidPaper},
		"確かめる日が 201 字": {w.user, chat.PaperRequest{Conversation: paperConversation, Answer: 1, Measures: chat.Measures{Check: long}}, chat.ErrInvalidPaper},
	} {
		if _, err := w.service.Paper(ctx, c.user, c.request); !errors.Is(err, c.want) {
			t.Errorf("%s: %v（%v のはず）", name, err, c.want)
		}
	}
	// 上限いっぱい（200 字）は通る。書いた文は、そのまま紙に載る
	full := strings.Repeat("対", chat.MeasureMaxRunes)
	paper, err := w.service.Paper(ctx, w.user, chat.PaperRequest{Conversation: paperConversation, Answer: 1,
		Measures: chat.Measures{Action: full, Owner: "店長", Due: "12 月末", Check: "1 月 10 日"}})
	if err != nil || paper.Measures.Action != full || paper.Measures.Owner != "店長" {
		t.Errorf("200 字の対策: %+v %v", paper.Measures, err)
	}
}

// T-528: 答えは、質問の記録の番号でも選べる。ほかの人の答え・ほかの会話の答え・ない番号は ErrNoAnswer、どちらの番号もなければ ErrInvalidPaper
func TestPaperByAnswerID(t *testing.T) {
	w := newPaperWorld(t, "", 100)
	ctx := context.Background()
	var other int
	if err := w.pool.QueryRow(ctx, "INSERT INTO users (email, sign_in) VALUES ('other@example.com', 'password') RETURNING user_id").Scan(&other); err != nil {
		t.Fatal(err)
	}
	w.answered(t, w.user, "売上を、店舗別に見る（直近 3 か月）", salesByStore)
	w.answered(t, w.user, "あいさつ", "")
	w.answered(t, w.user, "売れ筋・死に筋を見る（直近 3 か月・上位 2 件）", rankingTop)
	idOf := func(question string) (id int64) {
		t.Helper()
		if err := w.pool.QueryRow(ctx, "SELECT log_id FROM question_logs WHERE question = $1", question).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	ranking := idOf("売れ筋・死に筋を見る（直近 3 か月・上位 2 件）")
	paper, err := w.service.Paper(ctx, w.user, chat.PaperRequest{Conversation: paperConversation, AnswerID: ranking})
	if err != nil || paper.Title != "売れ筋・死に筋を見る（直近 3 か月・上位 2 件）" {
		t.Errorf("番号で選んだ紙: %q %v", paper.Title, err)
	}
	for name, c := range map[string]struct {
		user    int
		request chat.PaperRequest
		want    error
	}{
		"ほかの人の答え":  {other, chat.PaperRequest{Conversation: paperConversation, AnswerID: ranking}, chat.ErrNoAnswer},
		"ほかの会話の答え": {w.user, chat.PaperRequest{Conversation: "00000000-0000-4000-8000-000000000000", AnswerID: ranking}, chat.ErrNoAnswer},
		"ない番号":     {w.user, chat.PaperRequest{Conversation: paperConversation, AnswerID: ranking + 1000}, chat.ErrNoAnswer},
		"結果のない答え":  {w.user, chat.PaperRequest{Conversation: paperConversation, AnswerID: idOf("あいさつ")}, chat.ErrNoAnswer},
		"負の番号":     {w.user, chat.PaperRequest{Conversation: paperConversation, AnswerID: -1}, chat.ErrInvalidPaper},
		"番号がない":    {w.user, chat.PaperRequest{Conversation: paperConversation}, chat.ErrInvalidPaper},
	} {
		if _, err := w.service.Paper(ctx, c.user, c.request); !errors.Is(err, c.want) {
			t.Errorf("%s: %v（%v のはず）", name, err, c.want)
		}
	}
}

// T-531: 予測の当たり具合の紙は、7 日前の値との比べを、大きい・小さい・同じで書き分ける
func TestPaperOfAccuracySaysWhichIsSmaller(t *testing.T) {
	for score, want := range map[string]string{
		"0.8": "予測の誤差は、7 日前の値より 20.0% 小さい",
		"1.1": "予測の誤差は、7 日前の値より 10.0% 大きい",
		"1.0": "予測の誤差は、7 日前の値と同じ",
	} {
		w := newPaperWorld(t, "UPDATE forecast_scores SET score = "+score+", baseline_score = 1.0;", 100)
		w.answered(t, w.user, "予測の当たり具合を見る", `{"kind":"forecast_accuracy"}`)
		if paper := w.paper(t, context.Background(), 1); !strings.HasPrefix(paper.Summary, want) {
			t.Errorf("誤差 %s: %q（%q のはず）", score, paper.Summary, want)
		}
	}
}

// T-432: 紙を作るたびに、ガイドの回数に 1 回と数える（上限を超えたら 429）。質問ログに via が report、費用とトークンは 0 で残り、会話の履歴には出ない
func TestPaperCountsAsAGuideUseAndStaysOutOfTheHistory(t *testing.T) {
	w := newPaperWorld(t, "", 2)
	w.answered(t, w.user, "売上を、店舗別に見る（直近 3 か月）", salesByStore) // via が guide の行なので、ガイドの 1 回目に数える
	ctx := context.Background()
	before, err := w.ledger.Conversation(ctx, w.user, paperConversation)
	if err != nil {
		t.Fatal(err)
	}

	// ガイドの上限は 2。答えで 1 回、紙で 2 回目。次の紙は上限
	w.paper(t, ctx, 1)
	if _, err := w.service.Paper(ctx, w.user, chat.PaperRequest{Conversation: paperConversation, Answer: 1}); !errors.Is(err, usage.ErrLimitReached) {
		t.Errorf("上限を超えた紙: %v（ErrLimitReached のはず）", err)
	}

	var reports int
	var cost float64
	var tokens int
	var conversation *string
	err = w.pool.QueryRow(ctx, `SELECT count(*), coalesce(sum(cost_yen), 0)::float8, coalesce(sum(tokens), 0)::int, max(conversation_id::text)
		FROM question_logs WHERE via = 'report'`).Scan(&reports, &cost, &tokens, &conversation)
	if err != nil {
		t.Fatal(err)
	}
	if reports != 1 || cost != 0 || tokens != 0 || conversation != nil {
		t.Errorf("紙の記録: %d 件・%v 円・%d トークン・会話 %v（1 件・0・0・会話なしのはず）", reports, cost, tokens, conversation)
	}
	after, err := w.ledger.Conversation(ctx, w.user, paperConversation)
	if err != nil {
		t.Fatal(err)
	}
	if len(after) != len(before) {
		t.Errorf("会話の履歴の数が変わった: %d → %d", len(before), len(after))
	}
}
