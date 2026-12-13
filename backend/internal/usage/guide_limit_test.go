package usage_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
	"storechat/internal/domain/usage"
	ledgerdb "storechat/internal/usage"
)

// ガイドの回数の上限を perDay にした台帳（docs/adr/0028-guide-daily-limit.md）。文章の質問の上限は 1 人 1 日 questionsPerDay 回。
func guideLedger(pool *pgxpool.Pool, questionsPerDay, perDay int, now *time.Time) *ledgerdb.Ledger {
	return newLedger(pool, usage.Limits{QuestionsPerDay: questionsPerDay, YenPerDay: 100}, now).WithGuideLimit(perDay)
}

func recordGuide(t *testing.T, ledger *ledgerdb.Ledger, userID int) {
	t.Helper()
	if err := ledger.CheckGuide(context.Background(), userID); err != nil {
		t.Fatalf("記録の前の確認で断られました: %v", err)
	}
	if id, err := ledger.RecordGuide(context.Background(), userID, "ガイド", "answered"); err != nil || id == 0 {
		t.Fatalf("ガイドの答えを記録できません: %d %v", id, err)
	}
}

func expectGuideRefused(t *testing.T, ledger *ledgerdb.Ledger, userID int) {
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

// T-192: ガイドの答えは、全員の合計で上限ちょうどまでは通り、その次は、ほかの人でも、記録せずに断る。日本時間の 0 時で戻る
// （docs/adr/0030-open-google-login.md）
func TestGuideAnswersAreLimitedOverall(t *testing.T) {
	pool := dbtest.New(t)
	first, second, third := addUser(t, pool, "a@example.com"), addUser(t, pool, "b@example.com"), addUser(t, pool, "c@example.com")
	now := time.Date(2026, 12, 12, 23, 59, 59, 0, japan)
	ledger := guideLedger(pool, 100, 100, &now).WithGuideOverallLimit(3) // 1 人の上限は大きくして、全体の上限だけを確かめる

	recordGuide(t, ledger, first)
	recordGuide(t, ledger, second)
	recordGuide(t, ledger, first)
	// 4 回目は、まだ 1 回も使っていない人でも断る。使った人も断る
	expectGuideRefused(t, ledger, third)
	expectGuideRefused(t, ledger, first)
	if got := guideRows(t, pool); got != 3 {
		t.Errorf("ガイドの記録が %d 行です。断った分は記録せず、3 行のはずです", got)
	}

	now = time.Date(2026, 12, 13, 0, 0, 0, 0, japan)
	recordGuide(t, ledger, third)
}

// T-192: 全体の上限は、文章の質問の回数に影響されず、文章の質問も止めない
func TestGuideOverallLimitIsApartFromQuestions(t *testing.T) {
	pool := dbtest.New(t)
	first, second := addUser(t, pool, "a@example.com"), addUser(t, pool, "b@example.com")
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, japan)
	ledger := guideLedger(pool, 100, 100, &now).WithGuideOverallLimit(1)

	begin(t, ledger, first) // 文章の質問は、ガイドの合計に数えない
	begin(t, ledger, second)
	recordGuide(t, ledger, first)
	expectGuideRefused(t, ledger, second)
	begin(t, ledger, second) // ガイドが全体の上限でも、文章の質問はできる
}

// T-192: 上限を替えなければ、全体の上限は 500 回（501 回目で断る）
func TestGuideOverallLimitDefaultsTo500(t *testing.T) {
	pool := dbtest.New(t)
	first, second := addUser(t, pool, "a@example.com"), addUser(t, pool, "b@example.com")
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, japan)
	ledger := guideLedger(pool, 100, 1000, &now) // 全体の上限は、替えない
	if _, err := pool.Exec(context.Background(), `INSERT INTO question_logs (user_id, asked_at, question, outcome, via)
		SELECT $1, $2, 'ガイド', 'answered', 'guide' FROM generate_series(1, 499)`, first, now); err != nil {
		t.Fatal(err)
	}

	recordGuide(t, ledger, second) // 500 回目
	expectGuideRefused(t, ledger, second)
}

// T-192: 同時に、別々の人から届いても、全体の上限を超えて記録しない
func TestGuideOverallLimitHoldsWhenAnswersArriveTogether(t *testing.T) {
	pool := dbtest.New(t)
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, japan)
	ledger := guideLedger(pool, 100, 100, &now).WithGuideOverallLimit(5)

	const arrivals = 20
	var wg sync.WaitGroup
	results := make(chan error, arrivals)
	for i := range arrivals {
		user := addUser(t, pool, fmt.Sprintf("user%d@example.com", i))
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
	if recorded != 5 || guideRows(t, pool) != 5 {
		t.Errorf("記録できたのは %d 回（記録 %d 行）です。全体の上限の 5 回のはずです", recorded, guideRows(t, pool))
	}
}
