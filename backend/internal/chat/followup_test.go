package chat_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"storechat/internal/analytics"

	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	"storechat/internal/domain/usage"
	ledgerdb "storechat/internal/usage"
)

// 続きの質問（C-17。docs/adr/0027-follow-up-context.md）。
// AI の代わり。質問ごとに決まった選択を返し、受け取った「直前」を、呼ばれた順に残す（なければ nil）
type followAI struct {
	decisions map[string]chat.Decision
	got       []*chat.Previous
}

func (f *followAI) Choose(ctx context.Context, question string, data chat.DataPeriod) (chat.Decision, chat.Tokens, error) {
	return f.ChooseFollowUp(ctx, question, data, nil)
}

func (f *followAI) ChooseFollowUp(_ context.Context, question string, _ chat.DataPeriod, previous *chat.Previous) (chat.Decision, chat.Tokens, error) {
	f.got = append(f.got, previous)
	return f.decisions[question], chat.Tokens{}, nil
}

// last は、いちばん新しい呼び出しで受け取った「直前」。
func (f *followAI) last(t *testing.T) *chat.Previous {
	t.Helper()
	if len(f.got) == 0 {
		t.Fatal("AI が呼ばれていません")
	}
	return f.got[len(f.got)-1]
}

// expectPrevious は、受け取った「直前」が、question と tool・input（JSON として同じ）であることを確かめる。
func expectPrevious(t *testing.T, got *chat.Previous, question, tool, input string) {
	t.Helper()
	if got == nil {
		t.Fatalf("直前が渡っていません（期待: %s %s %s）", question, tool, input)
	}
	var gotInput, wantInput any
	if err := json.Unmarshal(got.Decision.Input, &gotInput); err != nil {
		t.Fatalf("直前の引数が読めません: %v %s", err, got.Decision.Input)
	}
	if err := json.Unmarshal([]byte(input), &wantInput); err != nil {
		t.Fatal(err)
	}
	if got.Question != question || got.Decision.Tool != tool || !reflect.DeepEqual(gotInput, wantInput) {
		t.Errorf("直前\n得た: %q %s %s\n期待: %q %s %s", got.Question, got.Decision.Tool, got.Decision.Input, question, tool, input)
	}
}

func expectNoPrevious(t *testing.T, got *chat.Previous) {
	t.Helper()
	if got != nil {
		t.Errorf("直前を渡さないはずです: %q %s %s", got.Question, got.Decision.Tool, got.Decision.Input)
	}
}

func TestFollowUps(t *testing.T) {
	pool := dbtest.WithFixture(t)
	ctx := context.Background()
	addUser := func(email string) int {
		var id int
		if err := pool.QueryRow(ctx, "INSERT INTO users (email, sign_in) VALUES ($1, 'password') RETURNING user_id", email).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	owner, other := addUser("f@example.com"), addUser("o@example.com")
	ledger := ledgerdb.NewLedger(pool, usage.Limits{QuestionsPerDay: 100, YenPerDay: 1000}, time.Now)
	ai := &followAI{decisions: map[string]chat.Decision{
		"月別の店舗売上を見せて": choose("get_sales", `{"group_by":["month","store"]}`),
		"先月は？":        choose("get_sales", `{"group_by":["month","store"],"period":"last_month"}`),
		"競合店の売上は？":    choose("refuse", `{"reason":"competitor_data"}`),
		"売上を見せて":      choose("ask_clarification", `{"topic":"period_and_dimension","keyword":""}`),
	}}
	service := chat.NewService(chat.Options{AI: ai, Sales: analyticspg.NewSales(pool), Usage: ledger, Memory: ledger})
	ask := func(userID int, conversation, question string) chat.Reply {
		t.Helper()
		reply, err := service.AnswerIn(ctx, userID, conversation, question)
		if err != nil {
			t.Fatalf("%s: %v", question, err)
		}
		return reply
	}
	started := uuid.NewString()

	t.Run("T-164 続きの質問には、直前の質問と選んだ集計が渡る", func(t *testing.T) {
		ask(owner, started, "月別の店舗売上を見せて")
		expectNoPrevious(t, ai.last(t))
		ask(owner, started, "先月は？")
		expectPrevious(t, ai.last(t), "月別の店舗売上を見せて", "get_sales", `{"group_by":["month","store"]}`)
	})

	t.Run("T-164 渡すのは、直前の 1 回だけ", func(t *testing.T) {
		conversation := uuid.NewString()
		ask(owner, conversation, "月別の店舗売上を見せて")
		ask(owner, conversation, "先月は？")
		ask(owner, conversation, "先月は？")
		expectPrevious(t, ai.last(t), "先月は？", "get_sales", `{"group_by":["month","store"],"period":"last_month"}`)
	})

	t.Run("T-164 会話の番号がないときは渡さない", func(t *testing.T) {
		ask(owner, "", "月別の店舗売上を見せて")
		ask(owner, "", "先月は？")
		expectNoPrevious(t, ai.last(t))
	})

	t.Run("T-164 直前が断りのときは渡さない", func(t *testing.T) {
		conversation := uuid.NewString()
		ask(owner, conversation, "競合店の売上は？")
		ask(owner, conversation, "先月は？")
		expectNoPrevious(t, ai.last(t))
	})

	t.Run("T-164 直前が聞き返しのときは、聞き返しを渡す", func(t *testing.T) {
		conversation := uuid.NewString()
		ask(owner, conversation, "売上を見せて")
		ask(owner, conversation, "先月は？")
		expectPrevious(t, ai.last(t), "売上を見せて", "ask_clarification", `{"topic":"period_and_dimension","keyword":""}`)
	})

	t.Run("T-164 直前がガイドの答えのときは渡さない", func(t *testing.T) {
		conversation := uuid.NewString()
		if _, err := service.Guide(ctx, owner, conversation, chat.GuideRequest{
			Topic: chat.GuideSales, GroupBy: guideDimensions(analytics.Month), Period: analytics.ThisMonth}); err != nil {
			t.Fatal(err)
		}
		ask(owner, conversation, "先月は？")
		expectNoPrevious(t, ai.last(t))
	})

	t.Run("T-165 ほかの人の会話の集計は使わない", func(t *testing.T) {
		ask(other, started, "先月は？")
		expectNoPrevious(t, ai.last(t))
	})

	t.Run("T-166 残してある集計が読めないときは、渡さずに答える", func(t *testing.T) {
		conversation := uuid.NewString()
		ask(owner, conversation, "月別の店舗売上を見せて")
		if _, err := pool.Exec(ctx, `UPDATE question_logs SET decision = '"読めない値"'::jsonb WHERE conversation_id = $1`, conversation); err != nil {
			t.Fatal(err)
		}
		reply := ask(owner, conversation, "先月は？")
		expectNoPrevious(t, ai.last(t))
		if reply.Outcome != chat.Answered {
			t.Errorf("続きでない質問と同じように、答えるはずです: %+v", reply)
		}
	})
}
