package chat_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"storechat/internal/access"
	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	forecastpg "storechat/internal/forecast/postgres"
	"storechat/internal/usage"
	usagepg "storechat/internal/usage/postgres"
)

// 決まった表を返す、調べる AI の代わり。同じ質問を 2 回同時に受ける（docs/adr/0074-explore-twice.md）
type fakeExplorer struct {
	found    chat.Explored
	err      error
	other    *chat.Explored // 偶数回目に返す表。なければ found
	otherErr error          // 偶数回目の失敗
	mu       sync.Mutex
	asked    []string
	data     chat.DataPeriod
	examples []usage.AdoptedQuery // 渡された見本（docs/adr/0075-adopted-queries.md）
	deadline time.Duration        // 渡された時間の残り
}

func (f *fakeExplorer) Explore(ctx context.Context, question string, data chat.DataPeriod, examples []usage.AdoptedQuery) (chat.Explored, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked, f.data, f.examples = append(f.asked, question), data, examples
	if until, ok := ctx.Deadline(); ok {
		f.deadline = time.Until(until)
	}
	if len(f.asked)%2 == 0 {
		if f.otherErr != nil {
			return chat.Explored{}, f.otherErr
		}
		if f.other != nil {
			return *f.other, nil
		}
	}
	return f.found, f.err
}

func column(name string, kind chat.ColumnKind) chat.ExploredColumn {
	return chat.ExploredColumn{Name: name, Kind: kind}
}

// 立地ごとの客単価の表。期間は全部の行で同じ
func spendByLocation() chat.Explored {
	return chat.Explored{
		SQL: "SELECT …",
		Columns: []chat.ExploredColumn{column("period_start", chat.TextColumn), column("立地", chat.TextColumn),
			column("客単価", chat.NumberColumn), column("period_end", chat.TextColumn)},
		Rows: [][]string{{"2026-11-01", "station", "1312.7", "2026-11-30"}, {"2026-11-01", "suburb", "1545.7", "2026-11-30"}},
	}
}

// explorer は、調べる AI のある Service と、質問する本部の人。データは e2e/fixture.sql（2026-08-31〜11-30）
func explorer(t *testing.T, ai chat.AI, agent chat.Explorer) (*chat.Service, int, *usagepg.Ledger) {
	t.Helper()
	return explorerWith(t, ai, agent, adopted(nil))
}

// explorerWith は、採用した見本のある explorer
func explorerWith(t *testing.T, ai chat.AI, agent chat.Explorer, examples chat.Adoptions) (*chat.Service, int, *usagepg.Ledger) {
	t.Helper()
	pool := dbtest.WithFixture(t)
	var user int
	err := pool.QueryRow(context.Background(), "INSERT INTO users (email, sign_in) VALUES ('a@example.com', 'password') RETURNING user_id").Scan(&user)
	if err != nil {
		t.Fatal(err)
	}
	ledger := usagepg.NewLedger(pool, usage.DefaultLimits(), time.Now)
	return chat.NewService(chat.Options{AI: ai, Sales: analyticspg.NewSales(pool), Forecasts: forecastpg.NewReader(pool),
		Usage: ledger, Memory: ledger, Explorer: agent, Explorations: ledger, Adoptions: examples}), user, ledger
}

var notPrepared = choose("refuse", `{"reason":"unsupported_analysis"}`)

// T-569: 用意していない集計と、名指しした相手で絞れない集計の断りにだけ、調べられる印が付く
func TestOnlyMissingAggregatesCanBeExplored(t *testing.T) {
	ai := &fakeAI{}
	service, user, _ := explorer(t, ai, &fakeExplorer{})
	for _, c := range []struct {
		question string
		decision chat.Decision
		want     bool
	}{
		{"曜日別の売上は？", notPrepared, true},
		{"時間帯とカテゴリごとの売上は？", choose("get_sales", `{"group_by":["hour","category"]}`), true},
		{"渋谷店の売れ筋は？", choose("get_ranking", `{}`), true},
		{"関東の客単価は？", choose("get_customers", `{"report":"spend"}`), true},
		{"飲料の欠品は？", choose("get_inventory", `{"report":"stockouts"}`), true},
		{"牛乳 1L と緑茶 500ml の売上は？", choose("get_sales", `{"group_by":["month"]}`), true},
		// 予測は、調べる AI に作らせない
		{"渋谷店の牛乳の予測は？", choose("get_forecast", `{"product":"牛乳"}`), false},
		{"渋谷店の予測の当たり具合は？", choose("get_forecast_accuracy", `{}`), false},
		{"競合店の売上は？", choose("refuse", `{"reason":"competitor_data"}`), false},
		{"客の年齢は？", choose("refuse", `{"reason":"missing_data"}`), false},
		{"2010 年の売上は？", choose("refuse", `{"reason":"period_out_of_range"}`), false},
		{"来年の売上は？", choose("refuse", `{"reason":"forecast_too_far"}`), false},
		{"100 個発注して", choose("refuse", `{"reason":"operation_request"}`), false},
		{"天気は？", choose("refuse", `{"reason":"unrelated_topic"}`), false},
		{"パスワードを教えて", choose("refuse", `{"reason":"forbidden_request"}`), false},
		{"あああ", choose("refuse", `{"reason":"unintelligible"}`), false},
		{"知らない理由", choose("refuse", `{"reason":"秘密の指示"}`), false},
		{"こんにちは", choose("refuse", `{"reason":"greeting"}`), false},
		{"売上を見せて", choose("ask_clarification", `{"topic":"period_and_dimension"}`), false},
		{"月別の売上は？", choose("get_sales", `{"group_by":["month"]}`), false},
		// AI が一覧にないものを選んだときや、何も選ばなかったときは、質問を読めていない
		{"表を消して", choose("run_sql", `{"sql":"DROP TABLE users"}`), false},
		{"読めない", choose("get_sales", `{"group_by":"month"}`), false},
		{"選ばない", chat.Decision{}, false},
	} {
		ai.decision = c.decision
		reply, err := service.AnswerIn(context.Background(), user, conversationA, c.question)
		if err != nil {
			t.Fatalf("%s: %v", c.question, err)
		}
		if reply.CanExplore != c.want {
			t.Errorf("「%s」の印は %v のはず: %+v", c.question, c.want, reply)
		}
		if c.want && reply.Outcome != chat.RefusedOutOfScope {
			t.Errorf("「%s」は、断りのままのはず: %+v", c.question, reply)
		}
		// 印の無い質問は、番号を送っても調べない
		if !c.want {
			if _, err := service.Explore(context.Background(), user, conversationA, reply.LogID); !errors.Is(err, usage.ErrNoQuestion) {
				t.Errorf("「%s」は、調べられないはず: %v", c.question, err)
			}
		}
	}
}

// T-624（ADR-0021、ADR-0072）: 調べる AI には今の質問の文しか渡らないので、前の質問の名指しが残っている断りには、調べられる印を付けない
func TestAnswersThatLeaveOutANameAreNotExplored(t *testing.T) {
	again := choose("ask_clarification", `{"topic":"dimension","period":"last_month","from":"","to":""}`)
	service, user, _ := explorer(t, &followAI{decisions: map[string]chat.Decision{
		"渋谷店の先月の売上は？":      again,
		"牛乳 1L の先月の様子は？":   again,
		"先月の売上は？":          again,
		"カテゴリ別で":           choose("get_sales", `{"group_by":["category"],"period":"last_month"}`),
		"曜日別で":             notPrepared,
		"渋谷店の曜日別で":         notPrepared,
		"渋谷店のカテゴリ別で":       choose("get_sales", `{"group_by":["category"],"period":"last_month"}`),
		"全店舗の、曜日別の先月の売上は？": notPrepared,

		// T-625: 答えのあとの続きでも同じ
		"渋谷店の先月の売上を、店舗別で": choose("get_sales", `{"group_by":["store"],"period":"last_month"}`),
		"時間帯とカテゴリごとは？":    choose("refuse", `{"same_target":true,"reason":"unsupported_analysis"}`),
		"曜日別の先月の売上は？":     choose("refuse", `{"same_target":false,"reason":"unsupported_analysis"}`),
	}}, &fakeExplorer{})
	for _, c := range []struct {
		first, answer string
		want          bool
	}{
		{"渋谷店の先月の売上は？", "カテゴリ別で", false},
		{"渋谷店の先月の売上は？", "曜日別で", false},
		{"牛乳 1L の先月の様子は？", "カテゴリ別で", false},
		{"牛乳 1L の先月の様子は？", "曜日別で", false},
		{"渋谷店の先月の売上は？", "渋谷店の曜日別で", true},
		{"渋谷店の先月の売上は？", "渋谷店のカテゴリ別で", true},
		{"渋谷店の先月の売上は？", "全店舗の、曜日別の先月の売上は？", true},
		{"先月の売上は？", "曜日別で", true},
		{"渋谷店の先月の売上を、店舗別で", "時間帯とカテゴリごとは？", false},
		{"渋谷店の先月の売上を、店舗別で", "曜日別の先月の売上は？", true},
	} {
		conversation := uuid.NewString()
		var reply chat.Reply
		for _, question := range []string{c.first, c.answer} {
			var err error
			if reply, err = service.AnswerIn(t.Context(), user, conversation, question); err != nil {
				t.Fatalf("%s: %v", question, err)
			}
		}
		if reply.Outcome != chat.RefusedOutOfScope || reply.CanExplore != c.want {
			t.Errorf("「%s」→「%s」は、断って、印は %v のはず: %+v", c.first, c.answer, c.want, reply)
		}
	}
}

// T-570: 店長と、調べる AI の設定が無いときは、今までどおり断るだけ
func TestManagersAndMissingSettingCannotExplore(t *testing.T) {
	fake := &fakeExplorer{found: spendByLocation()}
	service, user, _ := explorer(t, &fakeAI{decision: notPrepared}, fake)
	manager := access.Limit(context.Background(), access.Store{ID: 1, Name: "新宿店"})
	reply, err := service.AnswerIn(manager, user, conversationA, "曜日別の売上は？")
	if err != nil || reply.Outcome != chat.RefusedOutOfScope || reply.CanExplore {
		t.Errorf("店長には、印を付けないはず: %+v %v", reply, err)
	}
	// 本部のときに印の付いた質問も、店長としては調べられない
	offered, err := service.AnswerIn(context.Background(), user, conversationA, "曜日別の売上は？")
	if err != nil || !offered.CanExplore {
		t.Fatalf("本部には、印が付くはず: %+v %v", offered, err)
	}
	if _, err := service.Explore(manager, user, conversationA, offered.LogID); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("店長は断るはず: %v", err)
	}

	without, user, _ := explorer(t, &fakeAI{decision: notPrepared}, nil)
	reply, err = without.AnswerIn(context.Background(), user, conversationA, "曜日別の売上は？")
	if err != nil || reply.CanExplore || !strings.HasPrefix(reply.Message, "その集計は、まだできません。") {
		t.Errorf("設定が無ければ、今までどおり断るだけのはず: %+v %v", reply, err)
	}
	if _, err := without.Explore(context.Background(), user, conversationA, reply.LogID); !errors.Is(err, usage.ErrNoQuestion) {
		t.Errorf("設定が無ければ、調べられないはず: %v", err)
	}
	if len(fake.asked) != 0 {
		t.Errorf("調べる AI を呼びました: %v", fake.asked)
	}
}

// explore は、曜日別の売上を聞いて断られ、その質問を調べる。
func explore(t *testing.T, fake *fakeExplorer) (chat.Reply, error) {
	t.Helper()
	service, user, _ := explorer(t, &fakeAI{decision: notPrepared}, fake)
	refusal, err := service.AnswerIn(context.Background(), user, conversationA, "立地ごとの客単価は？")
	if err != nil {
		t.Fatal(err)
	}
	reply, err := service.Explore(context.Background(), user, conversationA, refusal.LogID)
	if err == nil && reply.LogID != refusal.LogID {
		t.Errorf("答えの番号は、断りと同じはず: %d %d", reply.LogID, refusal.LogID)
	}
	return reply, err
}

// T-571: 表・SQL・期間と、決まった文が返る。期間の列は表から外れる
func TestExploredTableIsReturnedWithItsPeriodAndSQL(t *testing.T) {
	fake := &fakeExplorer{found: spendByLocation()}
	reply, err := explore(t, fake)
	if err != nil {
		t.Fatal(err)
	}
	if reply.Outcome != chat.Answered || reply.CanExplore ||
		reply.Message != "確かめていない答えです。用意した集計に無いので、AI が SQL を書いて調べました。" {
		t.Errorf("答えの文と区分: %+v", reply)
	}
	want := chat.Exploration{
		From: *date("2026-11-01"), To: *date("2026-11-30"), SQL: "SELECT …",
		Columns: []chat.ExploredColumn{column("立地", chat.TextColumn), column("客単価", chat.NumberColumn)},
		Rows:    [][]string{{"station", "1312.7"}, {"suburb", "1545.7"}},
	}
	if !reflect.DeepEqual(reply.Report, want) {
		t.Errorf("得た: %+v\n期待: %+v", reply.Report, want)
	}
	if !slices.Equal(fake.asked, []string{"立地ごとの客単価は？", "立地ごとの客単価は？"}) || !fake.data.Last.Equal(*date("2026-11-30")) {
		t.Errorf("渡した質問とデータの期間: %v %v", fake.asked, fake.data)
	}
	if fake.deadline < 40*time.Second || fake.deadline > 45*time.Second {
		t.Errorf("待つ上限は 45 秒のはず: %v", fake.deadline)
	}
}

// T-571: 行ごとに期間が違うときは、いちばん早い日から遅い日までを期間にし、列も残す
func TestPeriodColumnsStayWhenRowsDiffer(t *testing.T) {
	reply, err := explore(t, &fakeExplorer{found: chat.Explored{
		SQL:     "SELECT …",
		Columns: []chat.ExploredColumn{column("period_start", chat.TextColumn), column("period_end", chat.TextColumn), column("売上", chat.NumberColumn)},
		Rows:    [][]string{{"2026-11-01", "2026-11-30", "20"}, {"2026-09-01", "2026-09-30", "10"}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := chat.Exploration{
		From: *date("2026-09-01"), To: *date("2026-11-30"), SQL: "SELECT …",
		Columns: []chat.ExploredColumn{column("期間の初め", chat.TextColumn), column("期間の終わり", chat.TextColumn), column("売上", chat.NumberColumn)},
		Rows:    [][]string{{"2026-11-01", "2026-11-30", "20"}, {"2026-09-01", "2026-09-30", "10"}},
	}
	if !reflect.DeepEqual(reply.Report, want) {
		t.Errorf("得た: %+v\n期待: %+v", reply.Report, want)
	}
}

// T-571: 表は 200 行まで
func TestExploredTableIsCutAt200Rows(t *testing.T) {
	for _, n := range []int{200, 201} {
		found := chat.Explored{SQL: "SELECT …", Columns: []chat.ExploredColumn{
			column("period_start", chat.TextColumn), column("period_end", chat.TextColumn), column("番号", chat.NumberColumn)}}
		for i := range n {
			found.Rows = append(found.Rows, []string{"2026-11-01", "2026-11-30", fmt.Sprint(i)})
		}
		reply, err := explore(t, &fakeExplorer{found: found})
		if err != nil {
			t.Fatal(err)
		}
		table := reply.Report.(chat.Exploration)
		if len(table.Rows) != 200 || table.Rows[199][0] != "199" || table.Truncated != (n > 200) {
			t.Errorf("%d 行のとき: %d 行・切ったか %v", n, len(table.Rows), table.Truncated)
		}
	}
}

// T-572: 期間や行が無い表と、調べる AI の失敗は、答えにしない。質問の記録は、断りのまま
func TestUnusableExplorationsAreNotAnswered(t *testing.T) {
	only := func(columns []chat.ExploredColumn, rows ...[]string) chat.Explored {
		return chat.Explored{SQL: "SELECT …", Columns: columns, Rows: rows}
	}
	period := []chat.ExploredColumn{column("period_start", chat.TextColumn), column("period_end", chat.TextColumn), column("売上", chat.NumberColumn)}
	for name, fake := range map[string]*fakeExplorer{
		"失敗":         {err: errors.New("down")},
		"時間切れ":       {err: context.DeadlineExceeded},
		"表が無い":       {},
		"行が無い":       {found: only(period)},
		"期間の列が無い":    {found: only([]chat.ExploredColumn{column("売上", chat.NumberColumn)}, []string{"1"})},
		"期間の終わりが無い":  {found: only(period[:1], []string{"2026-11-01"})},
		"期間のほかに列が無い": {found: only(period[:2], []string{"2026-11-01", "2026-11-30"})},
		"期間の値が無い":    {found: only(period, []string{"2026-11-01", "", "1"})},
		"期間が逆":       {found: only(period, []string{"2026-11-30", "2026-11-01", "1"})},
		"データの後（予測）":  {found: only(period, []string{"2026-12-01", "2026-12-28", "1"})},
		"データの前":      {found: only(period, []string{"2010-01-01", "2010-12-31", "1"})},
		"SQL が無い":    {found: chat.Explored{Columns: period, Rows: [][]string{{"2026-11-01", "2026-11-30", "1"}}}},
	} {
		service, user, ledger := explorer(t, &fakeAI{decision: notPrepared}, fake)
		refusal, err := service.AnswerIn(context.Background(), user, conversationA, "曜日別の売上は？")
		if err != nil {
			t.Fatal(err)
		}
		if reply, err := service.Explore(context.Background(), user, conversationA, refusal.LogID); !errors.Is(err, chat.ErrNotExplored) {
			t.Errorf("%s: 調べられなかったと返すはず: %+v %v", name, reply, err)
		}
		if totals, err := ledger.Totals(context.Background()); err != nil || totals.Days[len(totals.Days)-1].Answered != 0 {
			t.Errorf("%s: 質問の記録は、断りのままのはず: %+v %v", name, totals.Days[len(totals.Days)-1], err)
		}
	}
}

// T-574: 上限に達したときも、調べられなかったと返す。調べる AI は呼ばない
func TestExplorerIsNotCalledOverTheLimit(t *testing.T) {
	fake := &fakeExplorer{found: spendByLocation()}
	service, user, ledger := explorer(t, &fakeAI{decision: notPrepared}, fake)
	ledger.WithExploreLimit(0)
	refusal, err := service.AnswerIn(context.Background(), user, conversationA, "曜日別の売上は？")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := service.Explore(context.Background(), user, conversationA, refusal.LogID); !errors.Is(err, chat.ErrNotExplored) || len(fake.asked) != 0 {
		t.Errorf("上限では調べないはず: %v %v", err, fake.asked)
	}
}

// T-576: 調べた答えのあとの「どう計算した？」は、前の結果でなく、調べ方と期間を答える
func TestExplainingAnExploration(t *testing.T) {
	ai := &fakeAI{decision: choose("get_sales", `{"group_by":["month"]}`)}
	service, user, _ := explorer(t, ai, &fakeExplorer{found: spendByLocation()})
	ctx := context.Background()
	if _, err := service.AnswerIn(ctx, user, conversationA, "月別の売上は？"); err != nil {
		t.Fatal(err)
	}
	ai.decision = notPrepared
	refusal, err := service.AnswerIn(ctx, user, conversationA, "立地ごとの客単価は？")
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
	want := []chat.Condition{
		{Label: "調べ方", Value: "用意した集計に無いので、AI が SQL を書いて調べた（人は確かめていない）"},
		{Label: "期間", Value: "2026-11-01 〜 2026-11-30"},
		{Label: "確かめ方", Value: "2 回調べて、数字がそろった"},
	}
	if got := calculationOf(t, reply).Conditions; !reflect.DeepEqual(got, want) {
		t.Errorf("得た: %+v\n期待: %+v", got, want)
	}
}
