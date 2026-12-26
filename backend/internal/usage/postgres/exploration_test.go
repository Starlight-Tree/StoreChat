package postgres_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
	"storechat/internal/usage"
	"storechat/internal/usage/postgres"
)

// 調べる回数の上限を perDay にした台帳（docs/adr/0072-bigquery-fallback.md）
func exploreLedger(pool *pgxpool.Pool, perDay int, now *time.Time) *postgres.Ledger {
	return newLedger(pool, usage.Limits{QuestionsPerDay: 1000, YenPerDay: 100_000}, now).WithExploreLimit(perDay)
}

// refused は、userID の conversation に、断った質問を 1 つ残す。
func refused(t *testing.T, ledger *postgres.Ledger, userID int, conversation, question string) int64 {
	t.Helper()
	ctx := context.Background()
	id, err := ledger.Begin(ctx, userID, question)
	if err != nil {
		t.Fatal(err)
	}
	if err := ledger.Remember(ctx, id, conversation, nil); err != nil {
		t.Fatal(err)
	}
	finish(t, ledger, id, "refused_out_of_scope", usage.Tokens{})
	return id
}

// offered は、断った質問に、調べられる印を付けて残す。
func offered(t *testing.T, ledger *postgres.Ledger, userID int, conversation, question string) int64 {
	t.Helper()
	id := refused(t, ledger, userID, conversation, question)
	if err := ledger.OfferExploration(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	return id
}

func outcomeOf(t *testing.T, pool *pgxpool.Pool, id int64) string {
	t.Helper()
	var outcome string
	if err := pool.QueryRow(context.Background(), "SELECT outcome FROM question_logs WHERE log_id = $1", id).Scan(&outcome); err != nil {
		t.Fatal(err)
	}
	return outcome
}

// T-573: 調べられるのは、印の付いた本人の質問だけで、1 問 1 回
func TestOnlyTheOfferedQuestionOfTheUserIsExploredOnce(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	mine, other := addUser(t, pool, "a@example.com"), addUser(t, pool, "b@example.com")
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, japan)
	ledger := exploreLedger(pool, 30, &now)
	conversation := uuid.NewString()

	expectMissing := func(name string, userID int, conversation string, id int64) {
		t.Helper()
		if question, err := ledger.BeginExploration(ctx, userID, conversation, id); !errors.Is(err, usage.ErrNoQuestion) || question != "" {
			t.Errorf("%s: 見つからないはず: %q %v", name, question, err)
		}
	}
	id := offered(t, ledger, mine, conversation, "曜日別の売上は？")
	expectMissing("ほかの人の質問", other, conversation, id)
	expectMissing("ほかの会話", mine, uuid.NewString(), id)
	expectMissing("ない番号", mine, conversation, id+1000)
	expectMissing("印の無い質問", mine, conversation, refused(t, ledger, mine, conversation, "パスワードを教えて"))

	question, err := ledger.BeginExploration(ctx, mine, conversation, id)
	if err != nil || question != "曜日別の売上は？" {
		t.Fatalf("調べられるはず: %q %v", question, err)
	}
	if got := outcomeOf(t, pool, id); got != "refused_out_of_scope" {
		t.Errorf("答えが返るまでは、断りのままのはず: %s", got)
	}
	expectMissing("調べた後の質問", mine, conversation, id)

	if err := ledger.FinishExploration(ctx, id, []byte(`{"conditions":[]}`)); err != nil {
		t.Fatal(err)
	}
	if got := outcomeOf(t, pool, id); got != "answered" {
		t.Errorf("答えたあとは answered のはず: %s", got)
	}
	if basis, err := ledger.Recall(ctx, mine, conversation); err != nil || string(basis) != `{"conditions": []}` {
		t.Errorf("計算の条件が残っていません: %s %v", basis, err)
	}

	deleted := offered(t, ledger, mine, conversation, "時間帯別の客数は？")
	if _, err := ledger.DeleteConversation(ctx, mine, conversation); err != nil {
		t.Fatal(err)
	}
	expectMissing("削除した質問", mine, conversation, deleted)
	if err := ledger.FinishExploration(ctx, deleted, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	if got := outcomeOf(t, pool, deleted); got != "refused_out_of_scope" {
		t.Errorf("削除した質問には、書き足さないはず: %s", got)
	}
}

// T-574: 調べる回数は、全員の合計で数える。日本時間の 0 時で数え直す
func TestExplorationsAreLimitedOverall(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	first, second := addUser(t, pool, "a@example.com"), addUser(t, pool, "b@example.com")
	now := time.Date(2026, 12, 27, 23, 59, 0, 0, japan)
	ledger := exploreLedger(pool, 2, &now)
	conversation := uuid.NewString()

	for _, user := range []int{first, second} {
		if _, err := ledger.BeginExploration(ctx, user, conversation, offered(t, ledger, user, conversation, "質問")); err != nil {
			t.Fatal(err)
		}
	}
	over := offered(t, ledger, first, conversation, "3 つ目")
	if _, err := ledger.BeginExploration(ctx, first, conversation, over); !errors.Is(err, usage.ErrLimitReached) {
		t.Errorf("上限の断りのはず: %v", err)
	}
	// 上限で断ったときは、調べたことにしない。日が変われば、調べられる
	now = now.Add(time.Minute)
	if question, err := ledger.BeginExploration(ctx, first, conversation, over); err != nil || question != "3 つ目" {
		t.Errorf("日が変わったので、調べられるはず: %q %v", question, err)
	}
}

// T-574: 省いたときの上限は 30 回。同時に届いても超えない
func TestExplorationLimitHoldsForSimultaneousRequests(t *testing.T) {
	pool := dbtest.New(t)
	user := addUser(t, pool, "a@example.com")
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, japan)
	ledger := newLedger(pool, usage.Limits{QuestionsPerDay: 1000, YenPerDay: 100_000}, &now)
	conversation := uuid.NewString()
	var ids []int64
	for range usage.DefaultExplorationsPerDay + 5 {
		ids = append(ids, offered(t, ledger, user, conversation, "質問"))
	}

	var mu sync.Mutex
	var wait sync.WaitGroup
	passed := 0
	for _, id := range ids {
		wait.Go(func() {
			_, err := ledger.BeginExploration(context.Background(), user, conversation, id)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				passed++
			} else if !errors.Is(err, usage.ErrLimitReached) {
				t.Errorf("上限の断りのはず: %v", err)
			}
		})
	}
	wait.Wait()
	if passed != 30 {
		t.Errorf("%d 回調べました。30 回のはずです", passed)
	}
}
