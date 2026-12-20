package postgres_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
	"storechat/internal/usage"
)

// 会話の削除（docs/adr/0048-delete-conversation.md）

const deletedConversation = "3f2b8c1a-5d4e-4a7b-9c6d-1e2f3a4b5c6d"

func insertExchange(t *testing.T, pool *pgxpool.Pool, userID int, at time.Time) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO question_logs (user_id, asked_at, question, outcome, cost_yen, conversation_id, basis, reply, steps, decision)
		VALUES ($1, $2, '質問', 'answered', 1.25, $3, '{}', '{}', '[]', '{}')`, userID, at, deletedConversation)
	if err != nil {
		t.Fatal(err)
	}
}

// remaining は、残っている行の数、中身が消えた行の数、費用の合計。
func remaining(t *testing.T, pool *pgxpool.Pool) (rows, erased int, yen float64) {
	t.Helper()
	err := pool.QueryRow(context.Background(), `SELECT count(*),
		count(*) FILTER (WHERE question = '' AND reply IS NULL AND steps IS NULL AND basis IS NULL AND decision IS NULL AND conversation_id IS NULL),
		coalesce(sum(cost_yen), 0)::float8 FROM question_logs`).Scan(&rows, &erased, &yen)
	if err != nil {
		t.Fatal(err)
	}
	return rows, erased, yen
}

// T-369
func TestDeleteConversationErasesTheContentAndKeepsTheRecord(t *testing.T) {
	pool := dbtest.New(t)
	owner, other := addUser(t, pool, "a@example.com"), addUser(t, pool, "b@example.com")
	now := retentionBase
	ledger := newLedger(pool, usage.DefaultLimits(), &now)
	insertExchange(t, pool, owner, retentionBase)
	insertExchange(t, pool, owner, retentionBase)

	if found, err := ledger.DeleteConversation(context.Background(), other, deletedConversation); err != nil || found {
		t.Fatalf("ほかの人の会話は消せない: found=%v err=%v", found, err)
	}
	if _, erased, _ := remaining(t, pool); erased != 0 {
		t.Fatalf("ほかの人の操作で %d 行の中身が消えた", erased)
	}

	if found, err := ledger.DeleteConversation(context.Background(), owner, deletedConversation); err != nil || !found {
		t.Fatalf("本人は消せる: found=%v err=%v", found, err)
	}
	if rows, erased, yen := remaining(t, pool); rows != 2 || erased != 2 || yen != 2.5 {
		t.Errorf("行 %d・中身が消えた行 %d・費用 %v（2・2・2.5 のはず）", rows, erased, yen)
	}
	if found, err := ledger.DeleteConversation(context.Background(), owner, deletedConversation); err != nil || found {
		t.Errorf("2 度目は、見つからない: found=%v err=%v", found, err)
	}
}

// T-370
func TestDeletedRowsAreRemovedAfterThirtyDays(t *testing.T) {
	pool := dbtest.New(t)
	user := addUser(t, pool, "a@example.com")
	now := retentionBase
	ledger := newLedger(pool, usage.DefaultLimits(), &now)

	// 削除した会話の行は、質問の文が空
	insertLog(t, pool, user, retentionBase.AddDate(0, 0, -31), "31 日前")
	insertLog(t, pool, user, retentionBase.Add(-30*24*time.Hour-time.Minute), "")
	insertLog(t, pool, user, retentionBase.Add(-30*24*time.Hour+time.Minute), "")

	deleted, err := ledger.Purge(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if deleted != 1 {
		t.Errorf("消した数: %d（1 のはず）", deleted)
	}
	if got, want := questions(t, pool), []string{"31 日前", ""}; !reflect.DeepEqual(got, want) {
		t.Errorf("残った記録\n得た: %q\n期待: %q", got, want)
	}
}
