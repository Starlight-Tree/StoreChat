package usage_test

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/dbtest"
	"storechat/internal/domain/usage"
	ledgerdb "storechat/internal/usage"
)

var japan = time.FixedZone("JST", 9*60*60)

func addUser(t *testing.T, pool *pgxpool.Pool, email string) int {
	t.Helper()
	var id int
	err := pool.QueryRow(context.Background(),
		"INSERT INTO users (email, sign_in) VALUES ($1, 'password') RETURNING user_id", email).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func newLedger(pool *pgxpool.Pool, limits usage.Limits, now *time.Time) *ledgerdb.Ledger {
	return ledgerdb.NewLedger(pool, limits, func() time.Time { return *now })
}

func begin(t *testing.T, ledger *ledgerdb.Ledger, userID int) int64 {
	t.Helper()
	id, err := ledger.Begin(context.Background(), userID, "質問")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func finish(t *testing.T, ledger *ledgerdb.Ledger, id int64, outcome string, tokens usage.Tokens) {
	t.Helper()
	if err := ledger.Finish(context.Background(), id, outcome, tokens); err != nil {
		t.Fatal(err)
	}
}

func expectRefused(t *testing.T, ledger *ledgerdb.Ledger, userID int) {
	t.Helper()
	if _, err := ledger.Begin(context.Background(), userID, "質問"); !errors.Is(err, usage.ErrLimitReached) {
		t.Errorf("上限の断りのはず: %v", err)
	}
}

// T-43
func TestQuestionLimitPerUser(t *testing.T) {
	pool := dbtest.New(t)
	first, second := addUser(t, pool, "a@example.com"), addUser(t, pool, "b@example.com")
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, japan)
	ledger := newLedger(pool, usage.Limits{QuestionsPerDay: 3, YenPerDay: 100}, &now)

	for range 3 {
		begin(t, ledger, first)
	}
	expectRefused(t, ledger, first)
	expectRefused(t, ledger, first)
	begin(t, ledger, second) // 別のユーザーは使える
}

// T-44
func TestDailyCostLimit(t *testing.T) {
	pool := dbtest.New(t)
	first, second := addUser(t, pool, "a@example.com"), addUser(t, pool, "b@example.com")
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, japan)
	ledger := newLedger(pool, usage.Limits{QuestionsPerDay: 100, YenPerDay: 10}, &now)

	// Opus 5.5 の出力 2,000 トークンは 6.4 円
	spend := usage.Tokens{Model: "claude-opus-5-5", Output: 2000}
	finish(t, ledger, begin(t, ledger, first), "answered", spend)
	finish(t, ledger, begin(t, ledger, first), "answered", spend) // 合計 12.8 円
	expectRefused(t, ledger, first)
	expectRefused(t, ledger, second) // 費用の上限は、全員の合計
}

// T-46: 1 日は、日本時間の 0 時で変わる
func TestLimitResetsAtMidnightInJapan(t *testing.T) {
	pool := dbtest.New(t)
	user := addUser(t, pool, "a@example.com")
	now := time.Date(2026, 12, 11, 23, 59, 59, 0, japan)
	ledger := newLedger(pool, usage.Limits{QuestionsPerDay: 1, YenPerDay: 100}, &now)

	begin(t, ledger, user)
	expectRefused(t, ledger, user)

	now = time.Date(2026, 12, 12, 0, 0, 0, 0, japan)
	begin(t, ledger, user)
}

type record struct {
	userID   int
	askedAt  time.Time
	question string
	outcome  string
	tokens   int
	costYen  float64
}

func records(t *testing.T, pool *pgxpool.Pool) []record {
	t.Helper()
	rows, err := pool.Query(context.Background(),
		"SELECT user_id, asked_at, question, outcome, tokens, cost_yen::float8 FROM question_logs ORDER BY log_id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var all []record
	for rows.Next() {
		var r record
		if err := rows.Scan(&r.userID, &r.askedAt, &r.question, &r.outcome, &r.tokens, &r.costYen); err != nil {
			t.Fatal(err)
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return all
}

// T-48
func TestEveryQuestionIsRecorded(t *testing.T) {
	pool := dbtest.New(t)
	user := addUser(t, pool, "a@example.com")
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, japan)
	ledger := newLedger(pool, usage.Limits{QuestionsPerDay: 30, YenPerDay: 100}, &now)

	id, err := ledger.Begin(context.Background(), user, "月別の店舗売上を見せて")
	if err != nil {
		t.Fatal(err)
	}
	finish(t, ledger, id, "answered", usage.Tokens{Model: "claude-opus-5-5", Input: 1000, Output: 100})

	got := records(t, pool)
	if len(got) != 1 {
		t.Fatalf("%d 件", len(got))
	}
	r := got[0]
	if r.userID != user || !r.askedAt.Equal(now) || r.question != "月別の店舗売上を見せて" || r.outcome != "answered" || r.tokens != 1100 {
		t.Errorf("記録が違います: %+v", r)
	}
	// 入力 1,000 × $4 ＋ 出力 100 × $20（100 万トークンあたり）× 160 円 ＝ 0.96 円
	if math.Abs(r.costYen-0.96) > 0.005 {
		t.Errorf("費用: %.2f 円", r.costYen)
	}
}

// T-49
func TestRefusedAndFailedQuestionsAreRecorded(t *testing.T) {
	pool := dbtest.New(t)
	user := addUser(t, pool, "a@example.com")
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, japan)
	ledger := newLedger(pool, usage.Limits{QuestionsPerDay: 2, YenPerDay: 100}, &now)

	finish(t, ledger, begin(t, ledger, user), "refused_no_data", usage.Tokens{})
	finish(t, ledger, begin(t, ledger, user), "error", usage.Tokens{})
	expectRefused(t, ledger, user)

	var outcomes []string
	for _, r := range records(t, pool) {
		outcomes = append(outcomes, r.outcome)
	}
	if want := []string{"refused_no_data", "error", "refused_limit"}; !reflect.DeepEqual(outcomes, want) {
		t.Errorf("記録: %v", outcomes)
	}
}

// T-154: 上限で断った記録は、1 人 1 日 10 件までで、それより先は記録せずに断る（#46）
func TestLimitRefusalsAreRecordedUpToTenADay(t *testing.T) {
	pool := dbtest.New(t)
	user, other := addUser(t, pool, "a@example.com"), addUser(t, pool, "b@example.com")
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, japan)
	ledger := newLedger(pool, usage.Limits{QuestionsPerDay: 1, YenPerDay: 100}, &now)

	begin(t, ledger, user)
	for range 12 {
		expectRefused(t, ledger, user) // 11 件目からも、断りは返す
	}
	begin(t, ledger, other)
	expectRefused(t, ledger, other) // 別の人の断りは、別に数える

	refused := func() map[int]int {
		count := map[int]int{}
		for _, r := range records(t, pool) {
			if r.outcome == "refused_limit" {
				count[r.userID]++
			}
		}
		return count
	}
	if got := refused(); got[user] != 10 || got[other] != 1 {
		t.Errorf("断りの記録: %v", got)
	}

	// 次の日は、また記録する
	now = time.Date(2026, 12, 12, 12, 0, 0, 0, japan)
	begin(t, ledger, user)
	expectRefused(t, ledger, user)
	if got := refused(); got[user] != 11 {
		t.Errorf("次の日の断りの記録: %v", got)
	}
}

// T-155: 呼んでいる最中の質問は 20 円で数え、同時に届いても、費用の上限を超えるのは最後に通った 1 問の分まで。
// 使った量が分からない失敗は 3 円で数える（#47）
func TestQuestionsInFlightCountTwentyYen(t *testing.T) {
	pool := dbtest.New(t)
	user := addUser(t, pool, "a@example.com")
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, japan)
	ledger := newLedger(pool, usage.Limits{QuestionsPerDay: 100, YenPerDay: 30}, &now)

	first := begin(t, ledger, user)  // 呼んでいる最中は 20 円
	second := begin(t, ledger, user) // 20 円は上限の 30 円に届かないので通る（合計 40 円）
	expectRefused(t, ledger, user)   // 40 円で断る

	finish(t, ledger, first, "error", usage.Tokens{Unknown: true})
	finish(t, ledger, second, "error", usage.Tokens{Unknown: true})
	var costs []float64
	for _, r := range records(t, pool) {
		if r.outcome == "error" {
			costs = append(costs, r.costYen)
		}
	}
	if want := []float64{3, 3}; !reflect.DeepEqual(costs, want) {
		t.Errorf("失敗の費用: %v", costs)
	}
	begin(t, ledger, user) // 合計 6 円になったので、また通る
}

func TestCostInYen(t *testing.T) {
	cases := []struct {
		tokens usage.Tokens
		want   float64
	}{
		{usage.Tokens{Model: "claude-opus-5-5", Input: 1_000_000}, 640},
		{usage.Tokens{Model: "claude-opus-5-5", Output: 1_000_000}, 3200},
		{usage.Tokens{Model: "claude-haiku-5-5", Input: 1_000_000, Output: 1_000_000}, 96},
		// 料金を知らないモデルは、いちばん高い料金で数える（少なく数えない）
		{usage.Tokens{Model: "claude-unknown", Input: 1_000_000}, 1280},
		{usage.Tokens{}, 0},
	}
	for _, c := range cases {
		if got := usage.CostYen(c.tokens); math.Abs(got-c.want) > 0.001 {
			t.Errorf("%+v: %.3f 円。%.3f 円のはず", c.tokens, got, c.want)
		}
	}
}
