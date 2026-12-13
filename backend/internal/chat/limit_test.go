package chat_test

import (
	"context"
	"errors"
	"testing"
	"time"

	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	"storechat/internal/usage"
	usagepg "storechat/internal/usage/postgres"
)

func serviceWithLimit(t *testing.T, ai chat.AI, questionsPerDay int) (*chat.Service, int, func() []string) {
	t.Helper()
	pool := dbtest.WithFixture(t)
	var userID int
	err := pool.QueryRow(context.Background(),
		"INSERT INTO users (email, sign_in) VALUES ('a@example.com', 'password') RETURNING user_id").Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}
	ledger := usagepg.NewLedger(pool, usage.Limits{QuestionsPerDay: questionsPerDay, YenPerDay: 100}, time.Now)
	service := chat.NewService(chat.Options{AI: ai, Sales: analyticspg.NewSales(pool), Usage: ledger})

	outcomes := func() []string {
		var all []string
		err := pool.QueryRow(context.Background(),
			"SELECT coalesce(array_agg(outcome ORDER BY log_id), '{}') FROM question_logs").Scan(&all)
		if err != nil {
			t.Fatal(err)
		}
		return all
	}
	return service, userID, outcomes
}

// T-45
func TestAIIsNotCalledOverTheLimit(t *testing.T) {
	ai := &fakeAI{decision: choose("get_sales", `{"group_by":["month"]}`)}
	service, userID, outcomes := serviceWithLimit(t, ai, 1)

	first, err := service.Answer(context.Background(), userID, "月別の売上は？")
	if err != nil || first.Outcome != chat.Answered {
		t.Fatalf("1 回目: %+v %v", first, err)
	}
	second, err := service.Answer(context.Background(), userID, "月別の売上は？")
	if err != nil {
		t.Fatal(err)
	}
	if second.Outcome != chat.RefusedLimit || second.Result != nil || second.Message == "" {
		t.Errorf("上限の断りのはず: %+v", second)
	}
	if ai.calls != 1 {
		t.Errorf("AI を %d 回呼びました", ai.calls)
	}
	if got := outcomes(); len(got) != 2 || got[0] != "answered" || got[1] != "refused_limit" {
		t.Errorf("記録: %v", got)
	}
}

// T-49: AI を呼べなかった質問も記録する
func TestFailedQuestionIsRecordedAsError(t *testing.T) {
	service, userID, outcomes := serviceWithLimit(t, &fakeAI{err: errors.New("timeout")}, 30)

	if _, err := service.Answer(context.Background(), userID, "月別の売上は？"); !errors.Is(err, chat.ErrAIUnavailable) {
		t.Fatalf("ErrAIUnavailable のはず: %v", err)
	}
	if got := outcomes(); len(got) != 1 || got[0] != "error" {
		t.Errorf("記録: %v", got)
	}
}
