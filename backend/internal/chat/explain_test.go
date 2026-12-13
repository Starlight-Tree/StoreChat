package chat_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	"storechat/internal/domain/usage"
	forecastpg "storechat/internal/forecast/postgres"
	ledgerdb "storechat/internal/usage"
)

const (
	conversationA = "11111111-1111-4111-8111-111111111111"
	conversationB = "22222222-2222-4222-8222-222222222222"
)

var explain = choose("explain_calculation", `{}`)

// talk は、会話を覚える Service を作る。ask は、AI が decision を選んだときの、user への答え。データは e2e/fixture.sql
func talk(t *testing.T) (addUser func(email string) int, ask func(user int, conversation string, decision chat.Decision) chat.Reply) {
	t.Helper()
	pool := dbtest.WithFixture(t)
	ledger := ledgerdb.NewLedger(pool, usage.DefaultLimits(), time.Now)
	ai := &fakeAI{}
	service := chat.NewService(chat.Options{
		AI: ai, Sales: analyticspg.NewSales(pool), Forecasts: forecastpg.NewReader(pool), Usage: ledger, Memory: ledger,
	})
	addUser = func(email string) int {
		t.Helper()
		var id int
		err := pool.QueryRow(context.Background(),
			"INSERT INTO users (email, sign_in) VALUES ($1, 'password') RETURNING user_id", email).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	ask = func(user int, conversation string, decision chat.Decision) chat.Reply {
		t.Helper()
		ai.decision = decision
		reply, err := service.AnswerIn(context.Background(), user, conversation, "質問")
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}
	return addUser, ask
}

func calculationOf(t *testing.T, reply chat.Reply) chat.Calculation {
	t.Helper()
	calculation, ok := reply.Report.(chat.Calculation)
	if reply.Outcome != chat.Answered || !ok {
		t.Fatalf("計算方法の説明のはず: %+v", reply)
	}
	return calculation
}

func expectNothingToExplain(t *testing.T, name string, reply chat.Reply) {
	t.Helper()
	if reply.Outcome != chat.Clarify || reply.Report != nil || reply.Message == "" {
		t.Errorf("%s: 先に質問してもらう聞き返しのはず: %+v", name, reply)
	}
}

// T-100
func TestExplainsHowThePreviousAnswerWasCalculated(t *testing.T) {
	addUser, ask := talk(t)
	user := addUser("a@example.com")

	expectNothingToExplain(t, "まだ何も答えていない", ask(user, conversationA, explain))

	ask(user, conversationA, choose("get_sales", `{"group_by":["month","store"]}`))
	ask(user, conversationA, choose("refuse", `{"reason":"competitor_data"}`)) // 断りは、説明の対象にしない

	want := []chat.Condition{
		{Label: "指標", Value: "売上額の合計"},
		{Label: "切り口", Value: "月別・店舗別"},
		{Label: "期間", Value: "2026-09-01 〜 2026-11-30"},
	}
	// 説明のあとに、もう一度聞いても、同じ答えを説明する
	for range 2 {
		calculation := calculationOf(t, ask(user, conversationA, explain))
		if !reflect.DeepEqual(calculation.Conditions, want) {
			t.Errorf("条件: %+v", calculation.Conditions)
		}
		got := []string{
			calculation.DataFrom.Format(time.DateOnly),
			calculation.DataTo.Format(time.DateOnly),
			calculation.UpdatedOn.Format(time.DateOnly),
		}
		if !slices.Equal(got, []string{"2026-08-31", "2026-11-30", "2026-12-01"}) {
			t.Errorf("データの範囲と更新日: %v", got)
		}
	}
}

// failingSales は、fail の間、データの更新日を読めない。
type failingSales struct {
	*analyticspg.Sales
	fail bool
}

func (f *failingSales) UpdatedOn(ctx context.Context) (time.Time, error) {
	if f.fail {
		return time.Time{}, errors.New("DB につながりません")
	}
	return f.Sales.UpdatedOn(ctx)
}

// T-100 の境界: 直前の結果の条件を残せなかったら、その前の結果を、直前のものとして説明しない
func TestExplanationNeverFallsBackToAnOlderResult(t *testing.T) {
	pool := dbtest.WithFixture(t)
	var user int
	err := pool.QueryRow(context.Background(),
		"INSERT INTO users (email, sign_in) VALUES ('a@example.com', 'password') RETURNING user_id").Scan(&user)
	if err != nil {
		t.Fatal(err)
	}
	ledger := ledgerdb.NewLedger(pool, usage.DefaultLimits(), time.Now)
	sales := &failingSales{Sales: analyticspg.NewSales(pool)}
	ai := &fakeAI{}
	service := chat.NewService(chat.Options{AI: ai, Sales: sales, Usage: ledger, Memory: ledger})
	ask := func(decision chat.Decision) chat.Reply {
		t.Helper()
		ai.decision = decision
		reply, err := service.AnswerIn(context.Background(), user, conversationA, "質問")
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}

	ask(choose("get_sales", `{"group_by":["month"]}`))
	sales.fail = true
	if reply := ask(choose("get_ranking", `{}`)); reply.Outcome != chat.Answered {
		t.Fatalf("条件を残せなくても、結果は返すはず: %+v", reply)
	}
	sales.fail = false
	expectNothingToExplain(t, "条件を残せなかった結果のあと", ask(explain))
}

// T-101
func TestExplanationNeverUsesAnotherPersonOrConversation(t *testing.T) {
	addUser, ask := talk(t)
	owner, other := addUser("a@example.com"), addUser("b@example.com")
	ask(owner, conversationA, choose("get_sales", `{"group_by":["store"]}`))

	expectNothingToExplain(t, "ほかの人が、同じ会話の番号を送る", ask(other, conversationA, explain))
	expectNothingToExplain(t, "本人の、別の会話", ask(owner, conversationB, explain))
	expectNothingToExplain(t, "会話の番号がない", ask(owner, "", explain))
}

// T-100: どの種類の結果も、その結果の期間つきで説明できる
func TestEveryKindOfResultCanBeExplained(t *testing.T) {
	addUser, ask := talk(t)
	user := addUser("a@example.com")

	cases := []struct {
		name     string
		decision chat.Decision
		period   string // 条件のどれかの値が、これと一致する
	}{
		{"前月比", choose("get_sales", `{"group_by":["store"],"compare":"previous_month"}`), "2026-10-01 〜 2026-10-31"},
		{"ランキング", choose("get_ranking", `{}`), "2026-11-01 〜 2026-11-30"},
		{"在庫", choose("get_inventory", `{"report":"turnover"}`), "2026年11月"},
		{"欠品", choose("get_inventory", `{"report":"stockouts"}`), "2026年11月"},
		{"客単価", choose("get_customers", `{"report":"spend"}`), "2026年11月"},
		{"リピート率", choose("get_customers", `{"report":"repeat"}`), "2026年11月"},
		{"予測", choose("get_forecast", `{"product":"牛乳"}`), "2026-12-01 〜 2026-12-28"},
		{"当たり具合", choose("get_forecast_accuracy", `{}`), "2026-11-03 〜 2026-11-30"},
	}
	for _, c := range cases {
		if reply := ask(user, conversationA, c.decision); reply.Outcome != chat.Answered {
			t.Fatalf("%s: 答えるはず: %+v", c.name, reply)
		}
		calculation := calculationOf(t, ask(user, conversationA, explain))
		found := slices.ContainsFunc(calculation.Conditions, func(condition chat.Condition) bool {
			return condition.Value == c.period
		})
		if !found {
			t.Errorf("%s: 期間 %s がありません: %+v", c.name, c.period, calculation.Conditions)
		}
	}
}
