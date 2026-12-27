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
	for name, c := range map[string]struct{ sql, want string }{
		"文字の日付":    {"SELECT 1 WHERE d BETWEEN '2026-11-01' AND '2026-11-30'", "SELECT 1 WHERE d BETWEEN @period_start AND @period_end"},
		"DATE の後ろ": {"SELECT DATE '2026-11-01' AS a, date  '2026-11-30' AS b", "SELECT @period_start AS a, @period_end AS b"},
		"DATE( )":  {"SELECT DATE('2026-11-01'), DATE( '2026-11-30' )", "SELECT @period_start, @period_end"},
		"引用符が 2 つ": {`SELECT DATE "2026-11-01", "2026-11-30"`, "SELECT @period_start, @period_end"},
		"同じ日付が何度も": {"SELECT '2026-11-01', '2026-11-30' FROM t WHERE m = '2026-11-01'", "SELECT @period_start, @period_end FROM t WHERE m = @period_start"},
		"プロジェクトの名前の数字": {"SELECT '2026-11-01', '2026-11-30' FROM `portfolio-apps-2026.pos.sales`",
			"SELECT @period_start, @period_end FROM `portfolio-apps-2026.pos.sales`"},
		"コメントは外す":           {"SELECT '2026-11-01' -- 2026 年 11 月\n, /* 2025 */ '2026-11-30'", "SELECT @period_start \n,  @period_end"},
		"文字の中の記号は、コメントではない": {"SELECT '--', '/*', '2026-11-01', '2026-11-30'", "SELECT '--', '/*', @period_start, @period_end"},
	} {
		got, err := chat.Template(monthly(c.sql))
		if err != nil || got != c.want {
			t.Errorf("%s\n得た: %s（%v）\n期待: %s", name, got, err, c.want)
		}
	}
}

// T-591: 期間を入れ替えられない SQL は、理由を付けて断る
func TestSQLWithoutReplaceablePeriodIsNotAdoptable(t *testing.T) {
	byYear := monthly("SELECT '2026-11-01', '2026-11-30'")
	byYear.Columns = append([]chat.ExploredColumn{column("期間の初め", chat.TextColumn), column("期間の終わり", chat.TextColumn)}, byYear.Columns...)
	for name, c := range map[string]struct {
		answer chat.Exploration
		reason string
	}{
		"行ごとに期間が違う":    {byYear, "行ごとに期間が違う"},
		"期間の日付が無い":     {monthly("SELECT MIN(day_date), MAX(day_date) FROM sales"), "期間の日付が無い"},
		"終わりの日が無い":     {monthly("SELECT 1 WHERE d >= '2026-11-01'"), "期間の日付が無い"},
		"ほかの日付が残る":     {monthly("SELECT '2026-11-01', '2026-11-30' WHERE d <> '2026-11-03'"), "ほかの日付"},
		"ほかの年が残る":      {monthly("SELECT '2026-11-01', '2026-11-30' WHERE EXTRACT(YEAR FROM d) = 2026"), "ほかの日付"},
		"文字として読む日付":    {monthly("SELECT '2026-11-01', '2026-11-30' WHERE d >= PARSE_DATE('%F', '2026-11-01')"), "ほかの日付"},
		"TIMESTAMP の値": {monthly("SELECT '2026-11-01', '2026-11-30' WHERE t >= TIMESTAMP '2026-11-01'"), "ほかの日付"},
		"期間が 1 日だけ":    {chat.Exploration{From: *date("2026-11-30"), To: *date("2026-11-30"), SQL: "SELECT '2026-11-30'"}, "1 日だけ"},
		"SQL が空":       {monthly(" "), "期間の日付が無い"},
	} {
		got, err := chat.Template(c.answer)
		var blocked chat.NotAdoptable
		if !errors.As(err, &blocked) || !strings.Contains(err.Error(), c.reason) || got != "" {
			t.Errorf("%s: 「%s」で断るはず: %q %v", name, c.reason, got, err)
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
