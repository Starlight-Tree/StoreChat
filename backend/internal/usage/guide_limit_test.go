package usage_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
	"storechat/internal/usage"
)

// ガイドの回数の上限を perDay にした台帳（docs/adr/0028-guide-daily-limit.md）。文章の質問の上限は 1 人 1 日 questionsPerDay 回。
func guideLedger(pool *pgxpool.Pool, questionsPerDay, perDay int, now *time.Time) *usage.Ledger {
	return newLedger(pool, usage.Limits{QuestionsPerDay: questionsPerDay, YenPerDay: 100}, now).WithGuideLimit(perDay)
}

func recordGuide(t *testing.T, ledger *usage.Ledger, userID int) {
	t.Helper()
	if err := ledger.CheckGuide(context.Background(), userID); err != nil {
		t.Fatalf("記録の前の確認で断られました: %v", err)
	}
	if id, err := ledger.RecordGuide(context.Background(), userID, "ガイド", "answered"); err != nil || id == 0 {
		t.Fatalf("ガイドの答えを記録できません: %d %v", id, err)
	}
}

func expectGuideRefused(t *testing.T, ledger *usage.Ledger, userID int) {
	t.Helper()
	if err := ledger.CheckGuide(context.Background(), userID); !errors.Is(err, usage.ErrLimitReached) {
		t.Errorf("記録の前の確認は、上限の断りのはず: %v", err)
	}
	if id, err := ledger.RecordGuide(context.Background(), userID, "ガイド", "answered"); !errors.Is(err, usage.ErrLimitReached) || id != 0 {
		t.Errorf("記録は、上限の断りで、番号は 0 のはず: %d %v", id, err)
	}
}

func guideRows(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM question_logs WHERE via = 'guide'").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// T-171: 上限ちょうどまでは通り、その次は断る。断ったときは、記録が増えない
func TestGuideAnswersAreLimitedPerUser(t *testing.T) {
	pool := dbtest.New(t)
	user := addUser(t, pool, "a@example.com")
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, japan)
	ledger := guideLedger(pool, 100, 3, &now)

	for range 3 {
		recordGuide(t, ledger, user)
	}
	expectGuideRefused(t, ledger, user)
	expectGuideRefused(t, ledger, user)
	if got := guideRows(t, pool); got != 3 {
		t.Errorf("ガイドの記録が %d 行です。断った分は記録せず、3 行のはずです", got)
	}
}

// T-172: ガイドの回数は、文章の質問の回数と別に数える。ほかの人の分も数えない
func TestGuideLimitIsCountedApartFromQuestionsAndOtherUsers(t *testing.T) {
	pool := dbtest.New(t)
	first, second := addUser(t, pool, "a@example.com"), addUser(t, pool, "b@example.com")
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, japan)
	ledger := guideLedger(pool, 1, 2, &now) // 文章の質問は 1 回、ガイドは 2 回まで

	// 1 人目は、ガイドを使い切っても、文章の質問は 1 回できる
	recordGuide(t, ledger, first)
	recordGuide(t, ledger, first)
	expectGuideRefused(t, ledger, first)
	begin(t, ledger, first)
	expectRefused(t, ledger, first)

	// 2 人目は、文章の質問を使い切っても、ガイドは 2 回できる。1 人目の分は数えない
	begin(t, ledger, second)
	expectRefused(t, ledger, second)
	recordGuide(t, ledger, second)
	recordGuide(t, ledger, second)
	expectGuideRefused(t, ledger, second)
}

// T-173: 1 日は、日本時間の 0 時で変わる
func TestGuideLimitResetsAtMidnightInJapan(t *testing.T) {
	pool := dbtest.New(t)
	user := addUser(t, pool, "a@example.com")
	now := time.Date(2026, 12, 12, 23, 59, 59, 0, japan)
	ledger := guideLedger(pool, 100, 1, &now)

	recordGuide(t, ledger, user)
	expectGuideRefused(t, ledger, user)

	now = time.Date(2026, 12, 13, 0, 0, 0, 0, japan)
	recordGuide(t, ledger, user)
}

// T-174: 同時に届いても、上限を超えて記録しない
func TestGuideLimitHoldsWhenAnswersArriveTogether(t *testing.T) {
	pool := dbtest.New(t)
	user := addUser(t, pool, "a@example.com")
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, japan)
	ledger := guideLedger(pool, 100, 5, &now)

	const arrivals = 20
	var wg sync.WaitGroup
	results := make(chan error, arrivals)
	for range arrivals {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := ledger.RecordGuide(context.Background(), user, "ガイド", "answered")
			results <- err
		}()
	}
	wg.Wait()
	close(results)

	recorded := 0
	for err := range results {
		switch {
		case err == nil:
			recorded++
		case !errors.Is(err, usage.ErrLimitReached):
			t.Errorf("上限の断りか成功のはずです: %v", err)
		}
	}
	if recorded != 5 {
		t.Errorf("記録できたのは %d 回です。上限の 5 回のはずです", recorded)
	}
	if got := guideRows(t, pool); got != 5 {
		t.Errorf("ガイドの記録が %d 行です。5 行のはずです", got)
	}
}
