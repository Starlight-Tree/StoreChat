package postgres_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"storechat/internal/dbtest"
	"storechat/internal/usage"
	"storechat/internal/usage/postgres"
)

// 調べた質問の採用（docs/adr/0075-adopted-queries.md）

const exploredReply = `{"outcome": "answered", "result": {"kind": "exploration", "sql": "SELECT 1"}}`

// explored は、調べて答えた質問を 1 つ残す。reply は、会話の履歴に残る答え
func explored(t *testing.T, ledger *postgres.Ledger, userID int, conversation, question, reply string) int64 {
	t.Helper()
	ctx := context.Background()
	id := offered(t, ledger, userID, conversation, question)
	if _, err := ledger.BeginExploration(ctx, userID, conversation, id); err != nil {
		t.Fatal(err)
	}
	if err := ledger.FinishExploration(ctx, id, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if err := ledger.SaveReply(ctx, id, []byte(reply)); err != nil {
		t.Fatal(err)
	}
	return id
}

// listed は、一覧を「質問=見たかどうか」の並びにする
func listed(t *testing.T, ledger *postgres.Ledger) []string {
	t.Helper()
	found, err := ledger.Explorations(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, one := range found {
		names = append(names, one.Question+"="+string(one.Review))
	}
	return names
}

func expectList(t *testing.T, ledger *postgres.Ledger, name string, want ...string) {
	t.Helper()
	if got := listed(t, ledger); !reflect.DeepEqual(got, want) && len(got)+len(want) > 0 {
		t.Errorf("%s\n得た: %v\n期待: %v", name, got, want)
	}
}

// T-593: 一覧には、調べて答えた質問だけが、新しい順に並ぶ
func TestExplorationsAreListedNewestFirst(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	a, b := addUser(t, pool, "a@example.com"), addUser(t, pool, "b@example.com")
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, japan)
	ledger := exploreLedger(pool, 100, &now)
	expectList(t, ledger, "何も調べていない")

	explored(t, ledger, a, uuid.NewString(), "古い質問", exploredReply)
	now = now.Add(time.Minute)
	explored(t, ledger, b, uuid.NewString(), "ほかの人の質問", exploredReply)
	now = now.Add(time.Minute)
	verified := `{"outcome": "answered", "result": {"kind": "exploration", "sql": "SELECT 1", "verified_question": "古い質問"}}`
	explored(t, ledger, a, uuid.NewString(), "確かめ済みの答え", verified)
	offered(t, ledger, a, uuid.NewString(), "まだ調べていない")
	failed := offered(t, ledger, a, uuid.NewString(), "調べられなかった")
	if _, err := pool.Exec(ctx, "UPDATE question_logs SET explored_at = now(), reply = '{\"outcome\": \"refused_out_of_scope\"}' WHERE log_id = $1", failed); err != nil {
		t.Fatal(err)
	}
	conversation := uuid.NewString()
	explored(t, ledger, a, conversation, "削除した質問", exploredReply)
	if _, err := ledger.DeleteConversation(ctx, a, conversation); err != nil {
		t.Fatal(err)
	}
	expectList(t, ledger, "新しい順", "ほかの人の質問=pending", "古い質問=pending")

	found, err := ledger.Explorations(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if one := found[0]; one.ID == 0 || string(one.Reply) != `{"result": {"sql": "SELECT 1", "kind": "exploration"}, "outcome": "answered"}` || !one.ExploredAt.Equal(now.Add(-time.Minute)) {
		t.Errorf("質問の中身: %+v %s", one, one.Reply)
	}
}

// T-594: 採用・使わない・戻すで、並びと見本が変わる
func TestReviewMovesAnExploration(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	user := addUser(t, pool, "a@example.com")
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, japan)
	ledger := exploreLedger(pool, 100, &now)
	id := explored(t, ledger, user, uuid.NewString(), "欠品率は？", exploredReply)
	examples := func() []usage.AdoptedQuery {
		found, err := ledger.Adopted(ctx)
		if err != nil {
			t.Fatal(err)
		}
		return found
	}
	do := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	do(ledger.Reject(ctx, id))
	expectList(t, ledger, "使わない", "欠品率は？=rejected")
	do(ledger.Adopt(ctx, id, "SELECT @period_start", user))
	expectList(t, ledger, "使わないから採用", "欠品率は？=adopted")
	if got := examples(); !reflect.DeepEqual(got, []usage.AdoptedQuery{{ID: id, Question: "欠品率は？", SQL: "SELECT @period_start"}}) {
		t.Errorf("採用した見本: %+v", got)
	}
	do(ledger.Adopt(ctx, id, "SELECT 2", user)) // もう一度押しても、増えない
	if got := examples(); len(got) != 1 || got[0].SQL != "SELECT @period_start" {
		t.Errorf("2 度目の採用: %+v", got)
	}
	if one, err := ledger.Exploration(ctx, id); err != nil || one.Review != usage.ReviewAdopted || string(one.Reply) != `{"result": {"sql": "SELECT 1", "kind": "exploration"}}` {
		t.Errorf("採用した質問を読む: %+v %s %v", one, one.Reply, err)
	}
	do(ledger.Reopen(ctx, id))
	expectList(t, ledger, "取り消した", "欠品率は？=pending")
	do(ledger.Adopt(ctx, id, "SELECT @period_start", user))
	do(ledger.Reject(ctx, id))
	expectList(t, ledger, "採用から使わない", "欠品率は？=rejected")
	do(ledger.Reopen(ctx, id))
	expectList(t, ledger, "戻した", "欠品率は？=pending")
	if got := examples(); len(got) != 0 {
		t.Errorf("見本は残らないはず: %+v", got)
	}

	other := offered(t, ledger, user, uuid.NewString(), "まだ調べていない")
	for name, missing := range map[string]int64{"ない番号": id + 1000, "調べていない質問": other} {
		if _, err := ledger.Exploration(ctx, missing); !errors.Is(err, usage.ErrNoQuestion) {
			t.Errorf("%s: 読めないはず: %v", name, err)
		}
		for action, err := range map[string]error{"採用": ledger.Adopt(ctx, missing, "SELECT 1", user), "使わない": ledger.Reject(ctx, missing), "戻す": ledger.Reopen(ctx, missing)} {
			if !errors.Is(err, usage.ErrNoQuestion) {
				t.Errorf("%s・%s: 見つからないはず: %v", name, action, err)
			}
		}
	}
}

// T-594: 採用した質問は、質問の記録と、採用した人が消えても残る。取り消すと、もう出ない
func TestAdoptedQueriesOutliveTheLogs(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	asker, reviewer := addUser(t, pool, "a@example.com"), addUser(t, pool, "b@example.com")
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, japan)
	ledger := exploreLedger(pool, 100, &now)
	conversation := uuid.NewString()
	deleted := explored(t, ledger, asker, conversation, "会話を削除", exploredReply)
	old := explored(t, ledger, asker, uuid.NewString(), "90 日たった", exploredReply)
	explored(t, ledger, asker, uuid.NewString(), "採用していない", exploredReply)
	for _, id := range []int64{deleted, old} {
		if err := ledger.Adopt(ctx, id, "SELECT @period_start", reviewer); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := ledger.DeleteConversation(ctx, asker, conversation); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(0, 0, 91)
	if _, err := ledger.Purge(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "DELETE FROM users"); err != nil {
		t.Fatalf("採用した人の行も、消せるはず: %v", err)
	}
	expectList(t, ledger, "記録が消えたあと", "90 日たった=adopted", "会話を削除=adopted")
	if err := ledger.Reopen(ctx, old); err != nil {
		t.Fatal(err)
	}
	if err := ledger.Reject(ctx, deleted); err != nil {
		t.Fatal(err)
	}
	expectList(t, ledger, "取り消したあと")
}

// T-594: 見本は 50 件まで。使わない質問は、数えない
func TestAdoptionsHaveALimit(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	user := addUser(t, pool, "a@example.com")
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, japan)
	ledger := exploreLedger(pool, 1000, &now)
	if _, err := pool.Exec(ctx, `INSERT INTO adopted_queries (answer_id, question, sql, result, explored_at)
		SELECT 100000 + n, 'q' || n, 'SELECT 1', '{}', now() FROM generate_series(1, $1) n`, usage.MaxAdopted-1); err != nil {
		t.Fatal(err)
	}
	last := explored(t, ledger, user, uuid.NewString(), "50 件目", exploredReply)
	over := explored(t, ledger, user, uuid.NewString(), "51 件目", exploredReply)
	if err := ledger.Adopt(ctx, last, "SELECT 1", user); err != nil {
		t.Fatalf("50 件目は採用できるはず: %v", err)
	}
	if err := ledger.Adopt(ctx, over, "SELECT 1", user); !errors.Is(err, usage.ErrTooManyAdopted) {
		t.Errorf("51 件目は断るはず: %v", err)
	}
	if err := ledger.Adopt(ctx, last, "SELECT 1", user); err != nil {
		t.Errorf("採用済みを、もう一度押しても、断らないはず: %v", err)
	}
	if found, err := ledger.Adopted(ctx); err != nil || len(found) != 50 || usage.MaxAdopted != 50 {
		t.Errorf("見本の数: %d %v", len(found), err)
	}
}

// T-593: まだ見ていない・使わないは、新しいほうの 100 件まで。採用したものは、全部出る
func TestExplorationListIsCutAt100(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	user := addUser(t, pool, "a@example.com")
	now := time.Now()
	ledger := exploreLedger(pool, 1000, &now)
	if _, err := pool.Exec(ctx, `INSERT INTO question_logs (user_id, question, outcome, explorable, explored_at, reply)
		SELECT $1, 'q' || n, 'answered', true, now() - n * interval '1 minute', $2::jsonb FROM generate_series(1, 101) n`, user, exploredReply); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO adopted_queries (answer_id, question, sql, result, explored_at)
		VALUES (100000, '古い採用', 'SELECT 1', '{}', now() - interval '80 days')`); err != nil {
		t.Fatal(err)
	}
	got := listed(t, ledger)
	if len(got) != 101 || got[0] != "q1=pending" || got[99] != "q100=pending" || got[100] != "古い採用=adopted" {
		t.Errorf("%d 件: %s … %s", len(got), strings.Join(got[:1], ""), got[len(got)-1])
	}
}
