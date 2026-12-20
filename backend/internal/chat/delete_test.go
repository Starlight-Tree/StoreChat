package chat_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	"storechat/internal/usage"
	usagepg "storechat/internal/usage/postgres"
)

// 会話の削除と、回答を待っている質問・答えられなかった質問（docs/adr/0048-delete-conversation.md）

const monthlySales = "月別の店舗売上を見せて"

// hookAI は、選ぶ直前に during を呼び、fail なら呼べなかったことにする。
type hookAI struct {
	followAI
	during func()
	fail   bool
}

func (h *hookAI) Choose(ctx context.Context, question string, data chat.DataPeriod) (chat.Decision, chat.Tokens, error) {
	return h.ChooseFollowUp(ctx, question, data, nil)
}

func (h *hookAI) ChooseFollowUp(ctx context.Context, question string, data chat.DataPeriod, previous *chat.Previous) (chat.Decision, chat.Tokens, error) {
	if h.during != nil {
		h.during()
	}
	if h.fail {
		return chat.Decision{}, chat.Tokens{}, errors.New("timeout")
	}
	return h.followAI.ChooseFollowUp(ctx, question, data, previous)
}

type deletion struct {
	pool    *pgxpool.Pool
	userID  int
	ledger  *usagepg.Ledger
	ai      *hookAI
	service *chat.Service
}

func newDeletion(t *testing.T) deletion {
	t.Helper()
	pool := dbtest.WithFixture(t)
	var userID int
	err := pool.QueryRow(context.Background(),
		"INSERT INTO users (email, sign_in) VALUES ('a@example.com', 'password') RETURNING user_id").Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}
	ledger := usagepg.NewLedger(pool, usage.Limits{QuestionsPerDay: 100, YenPerDay: 1000}, time.Now)
	ai := &hookAI{followAI: followAI{decisions: map[string]chat.Decision{
		monthlySales: choose("get_sales", `{"group_by":["month","store"]}`),
		"先月は？":       choose("get_sales", `{"group_by":["month","store"],"period":"last_month"}`),
	}}}
	service := chat.NewService(chat.Options{AI: ai, Sales: analyticspg.NewSales(pool), Usage: ledger, Memory: ledger})
	return deletion{pool: pool, userID: userID, ledger: ledger, ai: ai, service: service}
}

// answered は、質問して、入口と同じように、返した答えを残す。
func (d deletion) answered(t *testing.T, conversation, question string) chat.Reply {
	t.Helper()
	reply, err := d.service.AnswerIn(context.Background(), d.userID, conversation, question)
	if err != nil {
		t.Fatalf("%s: %v", question, err)
	}
	if err := d.ledger.SaveReply(context.Background(), reply.LogID, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
	return reply
}

func (d deletion) delete(t *testing.T, conversation string) {
	t.Helper()
	found, err := d.ledger.DeleteConversation(context.Background(), d.userID, conversation)
	if err != nil || !found {
		t.Fatalf("削除できません: found=%v err=%v", found, err)
	}
}

// withContent は、質問の文・答え・経過・条件・選んだ集計のどれかが残っている行の数。
func (d deletion) withContent(t *testing.T) int {
	t.Helper()
	var rows int
	err := d.pool.QueryRow(context.Background(), `SELECT count(*) FROM question_logs
		WHERE question <> '' OR reply IS NOT NULL OR steps IS NOT NULL OR basis IS NOT NULL OR decision IS NOT NULL`).Scan(&rows)
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

// T-372
func TestQuestionDeletedWhileAnsweringStaysDeleted(t *testing.T) {
	d := newDeletion(t)
	conversation := uuid.NewString()
	d.answered(t, conversation, monthlySales)

	d.ai.during = func() { d.delete(t, conversation) }
	late := d.answered(t, conversation, "先月は？")
	if err := d.ledger.SaveSteps(context.Background(), late.LogID, []byte(`[]`)); err != nil {
		t.Fatal(err)
	}

	list, err := d.ledger.Conversations(context.Background(), d.userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Errorf("削除した会話が、一覧に戻りました: %+v", list)
	}
	if rows := d.withContent(t); rows != 0 {
		t.Errorf("中身の残った行: %d", rows)
	}
}

// T-373
func TestDeletingErasesQuestionsThatGotNoAnswer(t *testing.T) {
	d := newDeletion(t)
	conversation := uuid.NewString()
	d.answered(t, conversation, monthlySales)

	d.ai.fail = true
	if _, err := d.service.AnswerIn(context.Background(), d.userID, conversation, "山田さんの売上は？"); !errors.Is(err, chat.ErrAIUnavailable) {
		t.Fatalf("ErrAIUnavailable のはず: %v", err)
	}
	d.ai.fail = false
	// 答えられなかった質問をはさんでも、続きの質問は、その前の答えを引き継ぐ
	d.answered(t, conversation, "先月は？")
	expectPrevious(t, d.ai.last(t), monthlySales, "get_sales", `{"group_by":["month","store"]}`)

	// 上限で断った質問
	full := usagepg.NewLedger(d.pool, usage.Limits{QuestionsPerDay: 1, YenPerDay: 1000}, time.Now)
	limited := chat.NewService(chat.Options{AI: d.ai, Sales: analyticspg.NewSales(d.pool), Usage: full, Memory: full})
	reply, err := limited.AnswerIn(context.Background(), d.userID, conversation, "佐藤さんの売上は？")
	if err != nil || reply.Outcome != chat.RefusedLimit {
		t.Fatalf("上限の断りのはず: %+v %v", reply, err)
	}
	d.answered(t, conversation, "先月は？")
	expectPrevious(t, d.ai.last(t), "先月は？", "get_sales", `{"group_by":["month","store"],"period":"last_month"}`)

	d.delete(t, conversation)
	if rows := d.withContent(t); rows != 0 {
		t.Errorf("中身の残った行: %d", rows)
	}
}
