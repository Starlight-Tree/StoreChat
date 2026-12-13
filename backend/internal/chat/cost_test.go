package chat_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	"storechat/internal/domain/usage"
	ledgerdb "storechat/internal/usage"
)

func userWithLedger(t *testing.T, limits usage.Limits) (*pgxpool.Pool, int, *ledgerdb.Ledger) {
	t.Helper()
	pool := dbtest.WithFixture(t)
	var userID int
	err := pool.QueryRow(context.Background(),
		"INSERT INTO users (email, sign_in) VALUES ('a@example.com', 'password') RETURNING user_id").Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}
	return pool, userID, ledgerdb.NewLedger(pool, limits, time.Now)
}

// T-94: AI を呼んで失敗すると、使った量が分からない。仮の値のまま、1 日の費用に数える
func TestFailedAICallCountsTowardTheDailyCost(t *testing.T) {
	pool, userID, ledger := userWithLedger(t, usage.Limits{QuestionsPerDay: 30, YenPerDay: 5})
	ai := &fakeAI{err: errors.New("timeout")}
	service := chat.NewService(chat.Options{AI: ai, Sales: analyticspg.NewSales(pool), Usage: ledger})

	// 仮の値は 1 回 3 円。2 回で、上限の 5 円を超える
	for range 2 {
		if _, err := service.Answer(context.Background(), userID, "月別の売上は？"); !errors.Is(err, chat.ErrAIUnavailable) {
			t.Fatalf("ErrAIUnavailable のはず: %v", err)
		}
	}
	third, err := service.Answer(context.Background(), userID, "月別の売上は？")
	if err != nil || third.Outcome != chat.RefusedLimit {
		t.Errorf("上限の断りのはず: %+v %v", third, err)
	}
	if ai.calls != 2 {
		t.Errorf("AI を %d 回呼びました", ai.calls)
	}
}

// AI を呼んでいる最中に、利用者が接続を切る
type disconnectingAI struct{ disconnect context.CancelFunc }

func (a disconnectingAI) Choose(ctx context.Context, _ string, _ chat.DataPeriod) (chat.Decision, chat.Tokens, error) {
	a.disconnect()
	if err := ctx.Err(); err != nil {
		return chat.Decision{}, chat.Tokens{}, err // 打ち切られると、使った量が分からない
	}
	return choose("refuse", `{"reason":"unrelated_topic"}`), chat.Tokens{Model: "claude-opus-5-5", Output: 2000}, nil
}

// T-95: 利用者が接続を切っても、AI の呼び出しは打ち切らず、使った分を記録する
func TestAICallIsNotCutOffWhenTheUserDisconnects(t *testing.T) {
	pool, userID, ledger := userWithLedger(t, usage.DefaultLimits())
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	service := chat.NewService(chat.Options{AI: disconnectingAI{cancel}, Sales: analyticspg.NewSales(pool), Usage: ledger})

	if _, err := service.Answer(ctx, userID, "明日の天気は？"); err != nil {
		t.Fatal(err)
	}

	var cost float64
	if err := pool.QueryRow(context.Background(), "SELECT cost_yen::float8 FROM question_logs").Scan(&cost); err != nil {
		t.Fatal(err)
	}
	// Opus 5.5 の出力 2,000 トークンは 6.4 円
	if math.Abs(cost-6.4) > 0.005 {
		t.Errorf("費用: %.2f 円。6.40 円のはず", cost)
	}
}
