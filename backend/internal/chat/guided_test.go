package chat_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	"storechat/internal/usage"
	usagepg "storechat/internal/usage/postgres"
)

const guidedOutcome = chat.Outcome("guided")

// T-213。あいさつ・お礼・使い方の質問は、断らずに、固定の案内を返す（docs/adr/0037-guided-replies.md）
func TestGreetingThanksAndUsageQuestionsAreGuided(t *testing.T) {
	sales := &countingSales{Sales: analyticspg.NewSales(dbtest.WithFixture(t))}
	for reason, want := range map[string]string{
		"greeting":     "こんにちは。お店の売上・在庫・お客さんの数字と、販売数の予測をお答えします。何を知りたいですか？",
		"thanks":       "ほかに知りたい数字があれば、聞いてください。",
		"capabilities": "次のことを聞けます。売上（月・店舗・時間帯・地域・カテゴリ・商品ごと、前月や前年との比較）、売れ筋と死に筋、在庫の回転率と欠品、客数・客単価・リピート率（本部だけ）、28 日先までの販売数の予測、行事の商品の発注の期限、売上が動いた理由、切れるおそれが高い商品。",
	} {
		reply := answer(t, &fakeAI{decision: choose("refuse", `{"reason":"`+reason+`"}`)}, sales)
		if reply.Outcome != guidedOutcome || reply.Message != want || reply.Result != nil || reply.Report != nil {
			t.Errorf("%s: %+v", reason, reply)
		}
	}
}

// T-214。断りの文には、聞けることを入れる
func TestRefusalsSayWhatCanBeAsked(t *testing.T) {
	sales := &countingSales{Sales: analyticspg.NewSales(dbtest.WithFixture(t))}
	for reason, want := range map[string]string{
		"unrelated_topic":      "その話にはお答えできません。お店の売上・在庫・お客さんの数字と、販売数の予測なら聞けます。",
		"unsupported_analysis": "その集計は、まだできません。売上・在庫・お客さんの数字と、販売数の予測なら聞けます。",
		"operation_request":    "このアプリは分析専用で、発注や登録はできません。売れ行きや欠品なら確かめられます。",
		"missing_data":         "その内容のデータは、このアプリにありません。推測では答えません。売上・在庫・お客さんの数字なら聞けます。",
	} {
		reply := answer(t, &fakeAI{decision: choose("refuse", `{"reason":"`+reason+`"}`)}, sales)
		if reply.Message != want {
			t.Errorf("%s: %q", reason, reply.Message)
		}
	}
}

// T-215。期間は言ったが、何ごとかが無いときは、何ごとに見るかだけを聞き返す
func TestQuestionWithOnlyAPeriodAsksWhatToGroupBy(t *testing.T) {
	sales := &countingSales{Sales: analyticspg.NewSales(dbtest.WithFixture(t))}
	reply := answer(t, &fakeAI{decision: choose("ask_clarification", `{"topic":"dimension"}`)}, sales)
	if reply.Outcome != chat.Clarify || reply.Message != "何ごとに見ますか？ 例えば「先月の店舗別の売上」のように聞いてください。" {
		t.Errorf("%+v", reply)
	}
}

// T-216。案内の行をはさんでも、続きの質問には、その前の質問と集計が渡る
func TestFollowUpSkipsGuidedReplies(t *testing.T) {
	pool := dbtest.WithFixture(t)
	ctx := context.Background()
	var user int
	if err := pool.QueryRow(ctx, "INSERT INTO users (email, sign_in) VALUES ('g@example.com', 'password') RETURNING user_id").Scan(&user); err != nil {
		t.Fatal(err)
	}
	ledger := usagepg.NewLedger(pool, usage.Limits{QuestionsPerDay: 100, YenPerDay: 1000}, time.Now)
	ai := &followAI{decisions: map[string]chat.Decision{
		"月別の店舗売上を見せて": choose("get_sales", `{"group_by":["month","store"]}`),
		"ありがとう":       choose("refuse", `{"reason":"thanks"}`),
		"先月は？":        choose("get_sales", `{"group_by":["month","store"],"period":"last_month"}`),
	}}
	service := chat.NewService(chat.Options{AI: ai, Sales: analyticspg.NewSales(pool), Usage: ledger, Memory: ledger})
	conversation := uuid.NewString()
	for _, question := range []string{"月別の店舗売上を見せて", "ありがとう", "先月は？"} {
		if _, err := service.AnswerIn(ctx, user, conversation, question); err != nil {
			t.Fatalf("%s: %v", question, err)
		}
	}
	expectPrevious(t, ai.last(t), "月別の店舗売上を見せて", "get_sales", `{"group_by":["month","store"]}`)

	var outcome string
	if err := pool.QueryRow(ctx, "SELECT outcome FROM question_logs WHERE question = 'ありがとう'").Scan(&outcome); err != nil {
		t.Fatal(err)
	}
	if outcome != "guided" {
		t.Errorf("記録の区分: %q", outcome)
	}
}
