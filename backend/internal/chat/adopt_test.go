package chat_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"storechat/internal/chat"
	"storechat/internal/usage"
)

// 採用した SQL を見本にする（docs/adr/0075-adopted-queries.md）

// monthly は、2026 年 11 月の答え。sql だけを変える
func monthly(sql string) chat.Exploration {
	return chat.Exploration{From: *date("2026-11-01"), To: *date("2026-11-30"), SQL: sql,
		Columns: []chat.ExploredColumn{column("カテゴリ", chat.TextColumn), column("欠品率", chat.NumberColumn)}, Rows: [][]string{{"飲料", "2.82"}}}
}

// T-591: 答えの期間の日付だけを、入れ替えられる欄に替える
func TestPeriodDatesBecomeParameters(t *testing.T) {
	const where = " WHERE d BETWEEN '2026-11-01' AND '2026-11-30'"
	const replaced = " WHERE d BETWEEN @period_start AND @period_end"
	for name, c := range map[string]struct{ sql, want string }{
		"文字の日付":         {"SELECT 1" + where, "SELECT 1" + replaced},
		"DATE の後ろ":      {"SELECT DATE '2026-11-01' AS period_start, date  '2026-11-30' AS period_end" + where, "SELECT @period_start AS period_start, @period_end AS period_end" + replaced},
		"DATE( )":       {"SELECT 1 WHERE d >= DATE('2026-11-01') AND d <= DATE( '2026-11-30' )", "SELECT 1 WHERE d >= @period_start AND d <= @period_end"},
		"引用符が 2 つ":      {`SELECT 1 WHERE d >= DATE "2026-11-01" AND d <= "2026-11-30"`, "SELECT 1 WHERE d >= @period_start AND d <= @period_end"},
		"プロジェクトの名前の数字":  {"SELECT 1 FROM `portfolio-apps-2026.pos.sales`" + where, "SELECT 1 FROM `portfolio-apps-2026.pos.sales`" + replaced},
		"コメントは外す":       {"SELECT 1 -- 2026 年 11 月\n /* 2025 */" + where, "SELECT 1 \n " + replaced},
		"文字の中の記号は、そのまま": {"SELECT '--', '/*'" + where, "SELECT '--', '/*'" + replaced},
		"CAST で表示する": {"SELECT CAST('2026-11-01' AS DATE) AS period_start, CAST('2026-11-30' AS DATE) AS period_end" + where,
			"SELECT CAST(@period_start AS DATE) AS period_start, CAST(@period_end AS DATE) AS period_end" + replaced},
		"表の別名の付いた列": {"SELECT 1 FROM sales_daily AS sd WHERE sd.day_date BETWEEN DATE '2026-11-01' AND DATE '2026-11-30'",
			"SELECT 1 FROM sales_daily AS sd WHERE sd.day_date BETWEEN @period_start AND @period_end"},
		"月の表は = で、日の表は範囲で絞る": {"SELECT 1 FROM agg_store_month WHERE year_month = '2026-11-01' UNION ALL SELECT 1 FROM store_daily" + where,
			"SELECT 1 FROM agg_store_month WHERE year_month = @period_start UNION ALL SELECT 1 FROM store_daily" + replaced},
		"曜日・割合・丸め・単位・上位": {"SELECT EXTRACT(DAYOFWEEK FROM d), ROUND(SAFE_DIVIDE(a, b) * 100, 2), SUM(x) / 1000, COUNT(1) AS `1日あたり売上`" + where + " LIMIT 5",
			"SELECT EXTRACT(DAYOFWEEK FROM d), ROUND(SAFE_DIVIDE(a, b) * 100, 2), SUM(x) / 1000, COUNT(1) AS `1日あたり売上`" + replaced + " LIMIT 5"},
	} {
		got, err := chat.Template(monthly(c.sql))
		if err != nil || got != c.want {
			t.Errorf("%s\n得た: %s（%v）\n期待: %s", name, got, err, c.want)
		}
	}
}

// T-591: 期間を入れ替えられない SQL は、理由を付けて断る
func TestSQLWithoutReplaceablePeriodIsNotAdoptable(t *testing.T) {
	const where = " WHERE d BETWEEN '2026-11-01' AND '2026-11-30'"
	byYear := monthly("SELECT 1" + where)
	byYear.Columns = append([]chat.ExploredColumn{column("期間の初め", chat.TextColumn), column("期間の終わり", chat.TextColumn)}, byYear.Columns...)
	oneDay := monthly("SELECT 1 WHERE d = '2026-11-30'")
	oneDay.From = oneDay.To
	const notFiltered = "期間の初めと終わりの日で絞っていない"
	const otherUses = "決まった絞り方と表示のほか"
	const fixedValues = "期間に合わせて変わらない"
	for name, c := range map[string]struct {
		answer chat.Exploration
		reason string
	}{
		"行ごとに期間が違う":  {byYear, "行ごとに期間が違う"},
		"期間が 1 日だけ":  {oneDay, "1 日だけ"},
		"期間の日付が無い":   {monthly("SELECT MIN(day_date), MAX(day_date) FROM sales"), notFiltered},
		"SQL が空":     {monthly(" "), notFiltered},
		"終わりの日が無い":   {monthly("SELECT 1 WHERE d >= '2026-11-01'"), notFiltered},
		"表示にだけ使っている": {monthly("SELECT DATE '2026-11-01' AS period_start, DATE('2026-11-30') AS `period_end`, SUM(received) FROM inventory_daily"), notFiltered},
		"終わりは表示だけ":   {monthly("SELECT DATE '2026-11-01' AS period_start, DATE '2026-11-30' AS period_end FROM agg_store_month WHERE year_month = '2026-11-01'"), notFiltered},
		"ほかの日付が残る":   {monthly("SELECT 1" + where + " AND d <> '2026-11-03'"), "ほかの日付"},
		"ほかの年が残る":    {monthly("SELECT 1" + where + " AND EXTRACT(YEAR FROM d) = 2026"), "ほかの日付"},
		"文字として読む日付":  {monthly("SELECT 1" + where + " AND d >= PARSE_DATE('%F', '2026-11-01')"), "ほかの日付"},
		"時刻の型の日付":    {monthly("SELECT 1" + where + " AND t >= TIMESTAMP '2026-11-01'"), "ほかの日付"},
		// 期間を表示するだけの SQL は、書き方が違っても採用できない
		"CAST で表示するだけ":    {monthly("SELECT CAST('2026-11-01' AS DATE) AS period_start, CAST('2026-11-30' AS DATE) AS period_end, SUM(received) FROM inventory_daily"), notFiltered},
		"関数に包んで表示するだけ":    {monthly("SELECT MAX(DATE '2026-11-01') AS period_start, MAX(DATE '2026-11-30') AS period_end, SUM(received) FROM inventory_daily"), notFiltered},
		"かっこに包んで表示するだけ":   {monthly("SELECT (DATE '2026-11-01') AS period_start, (DATE '2026-11-30') AS period_end, SUM(received) FROM inventory_daily"), notFiltered},
		"WITH に置いて表示するだけ": {monthly("WITH p AS (SELECT DATE '2026-11-01' AS s, DATE '2026-11-30' AS e) SELECT p.s AS period_start, p.e AS period_end, SUM(received) FROM inventory_daily, p"), notFiltered},
		"GROUP BY に置くだけ":  {monthly("SELECT SUM(received) FROM inventory_daily GROUP BY DATE '2026-11-01', DATE '2026-11-30'"), notFiltered},
		"列を関数に包んで絞る":      {monthly("SELECT SUM(x) FROM sales_daily WHERE DATE_TRUNC(day_date, MONTH) BETWEEN '2026-11-01' AND '2026-11-30'"), notFiltered},
		// 見出しや文字に、年月が残る
		"見出しに年月":     {monthly("SELECT SUM(x) AS `2026年11月の売上` FROM sales_daily" + where), "ほかの日付"},
		"見出しに月":      {monthly("SELECT SUM(x) AS `11月の売上` FROM sales_daily" + where), "ほかの日付"},
		"文字に月":       {monthly("SELECT '11月' AS `月`, SUM(x) FROM sales_daily" + where), "ほかの日付"},
		"文字に年月の数字":   {monthly("SELECT 1" + where + " AND ym = '202611'"), "ほかの日付"},
		"文字に年月日の数字":  {monthly("SELECT 1" + where + " AND ymd = '20261115'"), "ほかの日付"},
		"数字の年月":      {monthly("SELECT 1" + where + " AND ym = 202611"), "ほかの日付"},
		"表でない名前の中の年": {monthly("SELECT `portfolio-apps-2026`" + where), "ほかの日付"},
		// 期間の日付を、決まった絞り方と表示のほかで使う
		"終わりの日だけの数":    {monthly("SELECT SUM(IF(d = '2026-11-30', x, 0))" + where), otherUses},
		"片方の表は、初めの日だけ": {monthly("SELECT 1 FROM a WHERE a.d >= '2026-11-01' UNION ALL SELECT 1 FROM b" + where), otherUses},
		"日ごとの列を = で絞る": {monthly("SELECT 1 FROM sales_daily WHERE day_date = '2026-11-01' UNION ALL SELECT 1" + where), otherUses},
		"初めと終わりで列が違う":  {monthly("SELECT 1 WHERE a.d >= '2026-11-01' AND b.d <= '2026-11-30' UNION ALL SELECT 1" + where), otherUses},
		// 期間に合わせて変わらない値
		"月の番号":      {monthly("SELECT 1" + where + " AND EXTRACT(MONTH FROM d) = 11"), fixedValues},
		"日数で割る":     {monthly("SELECT SUM(x) / 30" + where), fixedValues},
		"関数で、日数で割る": {monthly("SELECT SAFE_DIVIDE(SUM(x), 30)" + where), fixedValues},
		"日数を足し引きする": {monthly("SELECT 1" + where + " AND d2 >= DATE_SUB(d, INTERVAL 29 DAY)"), fixedValues},
		"年月の文字に直す":  {monthly("SELECT FORMAT_DATE('%m', d)" + where), fixedValues},
		"今日の日付":     {monthly("SELECT 1" + where + " AND d < CURRENT_DATE()"), fixedValues},
	} {
		got, err := chat.Template(c.answer)
		var blocked chat.NotAdoptable
		if !errors.As(err, &blocked) || !strings.Contains(err.Error(), c.reason) || got != "" {
			t.Errorf("%s: 「%s」で断るはず: %q %v", name, c.reason, got, err)
		}
	}
}

// T-596: 月ごとの表を使う見本は、月の初めから終わりまでの期間のときだけ使う。半端な期間だと、ひと月分の数を、その期間の数として出してしまう
func TestMonthlyExamplesNeedWholeMonths(t *testing.T) {
	for _, c := range []struct {
		name, sql, from, to string
		want                bool
	}{
		{"ひと月", "FROM agg_store_month WHERE year_month BETWEEN", "2026-11-01", "2026-11-30", true},
		{"ふた月", "FROM agg_store_month WHERE year_month BETWEEN", "2026-10-01", "2026-11-30", true},
		{"月の途中まで", "FROM agg_store_month WHERE year_month BETWEEN", "2026-11-01", "2026-11-10", false},
		{"月の途中から", "FROM `p.storechat_mart.agg_product_month` WHERE m BETWEEN", "2026-11-03", "2026-11-30", false},
		{"日ごとの表なら、途中でもよい", "FROM sales_daily WHERE day_date BETWEEN", "2026-11-01", "2026-11-10", true},
		// 月を = で絞る見本は、初めの月しか読まない。ふた月の期間に使うと、ひと月分の数を出してしまう
		{"月を = で絞る見本は、ひと月なら使う", "FROM agg_store_month WHERE year_month = DATE '2026-10-01'", "2026-10-01", "2026-10-31", true},
		{"月を = で絞る見本は、ふた月では使わない", "FROM agg_store_month WHERE year_month = DATE '2026-10-01'", "2026-10-01", "2026-11-30", false},
		{"文字の日付でも同じ", "FROM agg_store_month AS a WHERE a.year_month='2026-10-01'", "2026-10-01", "2026-11-30", false},
		{"月の列どうしをつなぐだけなら、ふた月でもよい", "FROM agg_store_month AS a JOIN agg_product_month AS b ON a.year_month = b.year_month WHERE a.year_month BETWEEN", "2026-10-01", "2026-11-30", true},
	} {
		found := matched(12)
		found.SQL = c.sql
		for _, row := range found.Rows {
			row[0], row[3] = c.from, c.to
		}
		service, user, _ := explorerWith(t, &fakeAI{decision: notPrepared}, &fakeExplorer{found: found, other: &found}, examples)
		refusal, err := service.AnswerIn(context.Background(), user, conversationA, "立地別の客単価は？")
		if err != nil {
			t.Fatal(err)
		}
		reply, err := service.Explore(context.Background(), user, conversationA, refusal.LogID)
		if c.want != (err == nil) || !c.want && !errors.Is(err, chat.ErrNotExplored) {
			t.Errorf("%s: 答えるはずか %v: %+v %v", c.name, c.want, reply, err)
		}
	}
}

// 決まった見本を返す、採用した SQL の置き場
type adopted []usage.AdoptedQuery

func (a adopted) Adopted(context.Context) ([]usage.AdoptedQuery, error) { return a, nil }

type brokenAdopted struct{}

func (brokenAdopted) Adopted(context.Context) ([]usage.AdoptedQuery, error) {
	return nil, errors.New("db is down")
}

var examples = adopted{{ID: 11, Question: "カテゴリごとの、今月の欠品率は？", SQL: "SELECT @period_start, @period_end"},
	{ID: 12, Question: "店舗の立地ごとの、今月の客単価は？", SQL: "SELECT 2, @period_start, @period_end"}}

// matched は、見本 id がそのまま流れて返った表
func matched(id int64) chat.Explored {
	found := spendByLocation()
	found.ExampleID = id
	return found
}

// T-596: 2 回とも同じ見本が使われたときだけ、確かめ済みになる
func TestVerifiedOnlyWhenBothRunsUseTheSameExample(t *testing.T) {
	for _, c := range []struct {
		name          string
		first, second chat.Explored
		want          string // 確かめた質問。空なら、確かめていない答え
	}{
		{"2 回とも同じ見本", matched(12), matched(12), "店舗の立地ごとの、今月の客単価は？"},
		{"片方だけ見本", matched(12), matched(0), ""},
		{"もう片方だけ見本", matched(0), matched(12), ""},
		{"違う見本", matched(11), matched(12), ""},
		{"見本なし", matched(0), matched(0), ""},
		{"渡していない見本", matched(99), matched(99), ""},
	} {
		fake := &fakeExplorer{found: c.first, other: &c.second}
		service, user, _ := explorerWith(t, &fakeAI{decision: notPrepared}, fake, examples)
		refusal, err := service.AnswerIn(context.Background(), user, conversationA, "立地別の、先月の客単価は？")
		if err != nil {
			t.Fatal(err)
		}
		reply, err := service.Explore(context.Background(), user, conversationA, refusal.LogID)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		message := "確かめていない答えです。用意した集計に無いので、AI が SQL を書いて調べました。"
		if c.want != "" {
			message = "人が確かめた SQL で調べました。"
		}
		if got := reply.Report.(chat.Exploration).VerifiedQuestion; got != c.want || reply.Message != message {
			t.Errorf("%s: 得た: %q %q", c.name, got, reply.Message)
		}
		if len(fake.examples) != 2 || fake.examples[1].ID != 12 || fake.examples[1].SQL != "SELECT 2, @period_start, @period_end" {
			t.Errorf("%s: 採用した見本を渡すはず: %+v", c.name, fake.examples)
		}
	}
}

// T-596: 同じ見本でも、期間の読み取りが違えば、答えない
func TestSameExampleWithDifferentPeriodsIsNotAnswered(t *testing.T) {
	october := matched(12)
	for _, row := range october.Rows {
		row[0], row[3] = "2026-10-01", "2026-10-31"
	}
	service, user, _ := explorerWith(t, &fakeAI{decision: notPrepared}, &fakeExplorer{found: matched(12), other: &october}, examples)
	refusal, err := service.AnswerIn(context.Background(), user, conversationA, "立地別の客単価は？")
	if err != nil {
		t.Fatal(err)
	}
	if reply, err := service.Explore(context.Background(), user, conversationA, refusal.LogID); !errors.Is(err, chat.ErrNotExplored) {
		t.Errorf("期間が違えば、断りのままのはず: %+v %v", reply, err)
	}
}

// T-595: 見本を読めないときは、答えない（確かめ済みかを決められない）。調べる AI は呼ばない
func TestExamplesMustBeReadable(t *testing.T) {
	fake := &fakeExplorer{found: spendByLocation()}
	service, user, _ := explorerWith(t, &fakeAI{decision: notPrepared}, fake, brokenAdopted{})
	refusal, err := service.AnswerIn(context.Background(), user, conversationA, "立地別の客単価は？")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Explore(context.Background(), user, conversationA, refusal.LogID); !errors.Is(err, chat.ErrNotExplored) || len(fake.asked) != 0 {
		t.Errorf("断りのままのはず: %v（聞いた回数 %d）", err, len(fake.asked))
	}
}

// T-597: 確かめ済みの答えの「どう計算した？」は、確かめた SQL で調べたことと、確かめた質問を答える
func TestExplainingAVerifiedExploration(t *testing.T) {
	ai := &fakeAI{decision: notPrepared}
	second := matched(12)
	service, user, _ := explorerWith(t, ai, &fakeExplorer{found: matched(12), other: &second}, examples)
	ctx := context.Background()
	refusal, err := service.AnswerIn(ctx, user, conversationA, "立地別の客単価は？")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Explore(ctx, user, conversationA, refusal.LogID); err != nil {
		t.Fatal(err)
	}
	ai.decision = explain
	reply, err := service.AnswerIn(ctx, user, conversationA, "どう計算した？")
	if err != nil {
		t.Fatal(err)
	}
	got := calculationOf(t, reply).Conditions
	if len(got) != 4 || got[0] != (chat.Condition{Label: "調べ方", Value: "用意した集計に無いので、人が確かめた SQL で調べた"}) ||
		got[1] != (chat.Condition{Label: "確かめた質問", Value: "店舗の立地ごとの、今月の客単価は？"}) {
		t.Errorf("得た: %+v", got)
	}
}
