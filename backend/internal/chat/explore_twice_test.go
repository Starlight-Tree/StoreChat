package chat_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"reflect"
	"strings"
	"testing"
	"time"

	"storechat/internal/chat"
	"storechat/internal/usage"
)

// 調べる AI に 2 回聞いて、数字がそろったときだけ答える（docs/adr/0074-explore-twice.md）

// november は、2026 年 11 月の表。初めの列は呼び名で、あとの列は数
func november(sql string, rows ...[]string) chat.Explored {
	found := chat.Explored{SQL: sql, Columns: []chat.ExploredColumn{column("period_start", chat.TextColumn), column("period_end", chat.TextColumn)}}
	for i := range rows[0] {
		kind := chat.NumberColumn
		if i == 0 {
			kind = chat.TextColumn
		}
		found.Columns = append(found.Columns, column(fmt.Sprintf("列%d", i+1), kind))
	}
	for _, row := range rows {
		found.Rows = append(found.Rows, append([]string{"2026-11-01", "2026-11-30"}, row...))
	}
	return found
}

// asker は、断られた質問を調べる関数を返す。呼ぶたびに、新しい質問になる
func asker(t *testing.T, agent chat.Explorer) (func() (chat.Reply, error), func() int) {
	t.Helper()
	service, user, ledger := explorer(t, &fakeAI{decision: notPrepared}, agent)
	ledger.WithExploreLimit(1000)
	ask := func() (chat.Reply, error) {
		refusal, err := service.AnswerIn(context.Background(), user, conversationA, "立地ごとの客単価は？")
		if err != nil {
			t.Fatal(err)
		}
		return service.Explore(context.Background(), user, conversationA, refusal.LogID)
	}
	answered := func() int {
		totals, err := ledger.Totals(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return totals.Days[len(totals.Days)-1].Answered
	}
	return ask, answered
}

// 2 つの質問がそろうまで待つ、調べる AI の代わり
type meetingExplorer struct{ arrived chan struct{} }

func (m meetingExplorer) Explore(ctx context.Context, _ string, _ chat.DataPeriod, _ []usage.AdoptedQuery) (chat.Explored, error) {
	select { // 相手がいれば会えて、いなければ待つ
	case m.arrived <- struct{}{}:
	case <-m.arrived:
	case <-time.After(3 * time.Second):
		return chat.Explored{}, errors.New("もう 1 つの質問が、同時に来ません")
	}
	return spendByLocation(), ctx.Err()
}

// T-584: 同じ質問を、2 つ同時に送る
func TestExplorerIsAskedTwiceAtTheSameTime(t *testing.T) {
	ask, _ := asker(t, meetingExplorer{arrived: make(chan struct{})})
	if _, err := ask(); err != nil {
		t.Errorf("同時に聞くはず: %v", err)
	}
}

// T-584: 片方でも使えなければ答えない
func TestBothExplorationsMustWork(t *testing.T) {
	noPeriod := chat.Explored{SQL: "SELECT …", Columns: []chat.ExploredColumn{column("客単価", chat.NumberColumn)}, Rows: [][]string{{"1312.7"}}}
	for name, fake := range map[string]*fakeExplorer{
		"片方が失敗":      {found: spendByLocation(), otherErr: errors.New("down")},
		"片方が時間切れ":    {found: spendByLocation(), otherErr: context.DeadlineExceeded},
		"片方に期間が無い":   {found: spendByLocation(), other: &noPeriod},
		"片方に行が無い":    {found: spendByLocation(), other: &chat.Explored{SQL: "SELECT …", Columns: spendByLocation().Columns}},
		"もう片方に期間が無い": {found: noPeriod, other: ptr(spendByLocation())},
	} {
		ask, answered := asker(t, fake)
		if reply, err := ask(); !errors.Is(err, chat.ErrNotExplored) || answered() != 0 {
			t.Errorf("%s: 調べられなかったと返すはず: %+v %v", name, reply, err)
		}
		if len(fake.asked) > 2 {
			t.Errorf("%s: 聞き直さないはず: %d 回", name, len(fake.asked))
		}
	}
}

// T-584: 1 日の上限は、質問の数で数える（調べる AI を呼んだ回数ではない）
func TestExploreLimitCountsQuestions(t *testing.T) {
	fake := &fakeExplorer{found: spendByLocation()}
	service, user, ledger := explorer(t, &fakeAI{decision: notPrepared}, fake)
	ledger.WithExploreLimit(2)
	for i := 1; i <= 3; i++ {
		refusal, err := service.AnswerIn(context.Background(), user, conversationA, "立地ごとの客単価は？")
		if err != nil {
			t.Fatal(err)
		}
		_, err = service.Explore(context.Background(), user, conversationA, refusal.LogID)
		if i <= 2 && err != nil || i == 3 && !errors.Is(err, usage.ErrLimitReached) {
			t.Errorf("%d 問目: %v", i, err)
		}
	}
	if len(fake.asked) != 4 {
		t.Errorf("2 問で 4 回聞くはず: %d 回", len(fake.asked))
	}
}

// T-585: 期間・行の数・数字がそろったときだけ答える
func TestAnswersOnlyWhenTheNumbersAgree(t *testing.T) {
	october := november("SELECT …", []string{"station", "1312.7"}, []string{"suburb", "1545.7"})
	for _, row := range october.Rows {
		row[0], row[1] = "2026-10-01", "2026-10-31"
	}
	units := november("SELECT …", []string{"station", "1,312.7 円"}, []string{"suburb", "1,545.7円"})
	units.Columns[3].Kind = chat.TextColumn
	long, longer := [][]string{}, [][]string{}
	for i := range 201 {
		long = append(long, []string{"a", fmt.Sprint(i)})
		longer = append(longer, []string{"a", fmt.Sprint(i + i/200)}) // 201 行目だけが違う
	}
	table := func(rows ...[]string) chat.Explored { return november("SELECT …", rows...) }
	spend := table([]string{"station", "1312.7"}, []string{"suburb", "1545.7"})

	fake := &fakeExplorer{}
	ask, _ := asker(t, fake)
	for _, c := range []struct {
		name string
		a, b chat.Explored
		want bool
	}{
		{"同じ表", spend, spend, true},
		{"呼び名と並び順が違う", spend, table([]string{"郊外", "1545.7"}, []string{"駅チカ", "1312.7"}), true},
		{"丸めの桁が違う", spend, table([]string{"station", "1312.710570361787"}, []string{"suburb", "1545.6790841299562"}), true},
		{"整数に丸めた", spend, table([]string{"station", "1313"}, []string{"suburb", "1546"}), true},
		{"余分な列がある", spend, table([]string{"station", "81566584", "62136", "1312.7"}, []string{"suburb", "47052017", "30441", "1545.7"}), true},
		{"桁区切りと単位が付いている", spend, units, true},
		{"指数で書いてある", table([]string{"計", "47052017"}), table([]string{"計", "4.7052017E7"}), true},
		{"行の組み替えが要る", table([]string{"a", "5"}, []string{"b", "7"}), table([]string{"a", "7", "5"}, []string{"b", "5", "9"}), true},

		{"数が違う（本番の誤答）", table([]string{"station", "81566584", "62136", "1312.7"}, []string{"suburb", "47052017", "30441", "1545.7"}),
			table([]string{"station", "81566584", "12427200", "6.563552851808935"}, []string{"suburb", "47052017", "6088200", "7.7283954206497816"}), false},
		{"数が違う（評価の誤答）", table([]string{"通常日", "3614476.7"}, []string{"特売日", "720867.9"}), table([]string{"通常日", "4264427"}, []string{"特売日", "4362397.1"}), false},
		{"最後の桁が違う", spend, table([]string{"station", "1312.8"}, []string{"suburb", "1545.7"}), false},
		{"整数が 1 だけ違う", table([]string{"計", "47052017"}), table([]string{"計", "47052018"}), false},
		{"期間が違う", spend, october, false},
		{"行の数が違う", spend, table([]string{"station", "1312.7"}), false},
		{"数が別の行にある", table([]string{"a", "1", "2"}, []string{"b", "3", "4"}), table([]string{"a", "1", "4"}, []string{"b", "3", "2"}), false},
		{"同じ行を 2 度使わない", table([]string{"a", "5"}, []string{"b", "5"}), table([]string{"a", "5"}, []string{"b", "7"}), false},
		{"同じ数を 2 度使わない", table([]string{"a", "5", "5"}), table([]string{"a", "5", "7"}), false},
		{"片方だけ数の無い行がある", table([]string{"a", "5"}, []string{"b", ""}), table([]string{"a", "5"}, []string{"b", "7"}), false},
		{"201 行目が違う", table(long...), table(longer...), false},

		{"数の無い表で、文字が同じ", table([]string{"牛乳"}, []string{"緑茶"}), table([]string{"緑茶"}, []string{"牛乳"}), true},
		{"数の無い表で、文字が違う", table([]string{"牛乳"}, []string{"緑茶"}), table([]string{"牛乳"}, []string{"豆腐"}), false},
		{"片方だけ数がある", table([]string{"牛乳"}), table([]string{"牛乳", "5"}), false},
	} {
		for _, pair := range [][2]chat.Explored{{c.a, c.b}, {c.b, c.a}} { // どちらが先でも同じ
			fake.found, fake.other = pair[0], &pair[1]
			reply, err := ask()
			if c.want && err != nil || !c.want && !errors.Is(err, chat.ErrNotExplored) {
				t.Errorf("%s: 答えるはずか %v: %+v %v", c.name, c.want, reply.Report, err)
			}
		}
	}
}

// T-586: 出すのは、数字の少ないほうの表と、その SQL
func TestTheTableWithFewerNumbersIsShown(t *testing.T) {
	few := november("SELECT 少ない", []string{"station", "1312.7"}, []string{"suburb", "1545.7"})
	many := november("SELECT 多い", []string{"station", "9", "1312.71"}, []string{"suburb", "8", "1545.68"})
	fake := &fakeExplorer{}
	ask, _ := asker(t, fake)
	for _, pair := range [][2]chat.Explored{{few, many}, {many, few}} {
		fake.found, fake.other = pair[0], &pair[1]
		reply, err := ask()
		if err != nil {
			t.Fatal(err)
		}
		got := reply.Report.(chat.Exploration)
		if got.SQL != "SELECT 少ない" || !reflect.DeepEqual(got.Rows, [][]string{{"station", "1312.7"}, {"suburb", "1545.7"}}) {
			t.Errorf("数字の少ないほうを出すはず: %+v", got)
		}
	}
}

// T-587: そろわないときは、質問の記録は断りのままで、2 つの SQL と理由をログに残す
func TestDisagreementIsLogged(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })

	ask, answered := asker(t, &fakeExplorer{found: november("SELECT 一つ目", []string{"計", "1"}), other: ptr(november("SELECT 二つ目", []string{"計", "2"}))})
	if _, err := ask(); !errors.Is(err, chat.ErrNotExplored) || answered() != 0 {
		t.Errorf("断りのままのはず: %v（答えた数 %d）", err, answered())
	}
	for _, want := range []string{"SELECT 一つ目", "SELECT 二つ目", "数字が違います"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("ログに「%s」がありません: %s", want, logs.String())
		}
	}
}

func ptr(found chat.Explored) *chat.Explored { return &found }
