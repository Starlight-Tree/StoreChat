package chat_test

import (
	"context"
	"testing"
	"time"

	"storechat/internal/analytics"

	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	forecastpg "storechat/internal/forecast/postgres"
	"storechat/internal/usage"
	usagepg "storechat/internal/usage/postgres"
)

// readCountingSales は、お店のデータの読み出し（期間と集計）の回数を数える。
type readCountingSales struct {
	chat.Sales
	reads int
}

func (s *readCountingSales) DataPeriod(ctx context.Context) (time.Time, time.Time, error) {
	s.reads++
	return s.Sales.DataPeriod(ctx)
}

func (s *readCountingSales) Total(ctx context.Context, query analytics.Query) (analytics.Result, error) {
	s.reads++
	return s.Sales.Total(ctx, query)
}

// T-171: 上限を超えたガイドは、集計せず、記録せずに、上限の断りを返す（docs/adr/0028-guide-daily-limit.md）
func TestGuideOverTheLimitIsRefusedWithoutAggregatingOrRecording(t *testing.T) {
	pool := dbtest.WithFixture(t)
	var userID int
	err := pool.QueryRow(context.Background(),
		"INSERT INTO users (email, sign_in) VALUES ('g@example.com', 'password') RETURNING user_id").Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}
	ledger := usagepg.NewLedger(pool, usage.DefaultLimits(), time.Now).WithGuideLimit(2)
	sales := &readCountingSales{Sales: analyticspg.NewSales(pool)}
	service := chat.NewService(chat.Options{AI: &fakeAI{}, Sales: sales, Forecasts: forecastpg.NewReader(pool),
		Usage: ledger, Memory: ledger})
	ctx := context.Background()
	request := chat.GuideRequest{Topic: chat.GuideSales, GroupBy: guideDimensions(analytics.Month), Period: analytics.ThisMonth}

	for i := range 2 {
		if reply, err := service.Guide(ctx, userID, "", request); err != nil || reply.Outcome != chat.Answered || reply.LogID == 0 {
			t.Fatalf("上限までは答えるはず（%d 回目）: %+v %v", i+1, reply, err)
		}
	}
	readsBefore := sales.reads
	if readsBefore == 0 {
		t.Fatal("答えたときは、お店のデータを読むはずです")
	}

	reply, err := service.Guide(ctx, userID, "", request)
	if err != nil {
		t.Fatal(err)
	}
	if reply.Outcome != chat.RefusedLimit || reply.Result != nil || reply.LogID != 0 {
		t.Errorf("上限の断りで、結果も記録の番号もないはず: %+v", reply)
	}
	// 断りの文は、画面のボタンと同じ名前で書く
	if want := "「選んで質問する」を今日使える回数を、使い切りました。明日また使えます。"; reply.Message != want {
		t.Errorf("断りの文\n得た: %s\n期待: %s", reply.Message, want)
	}
	if sales.reads != readsBefore {
		t.Errorf("断るときに、お店のデータを %d 回読みました。読まないはずです", sales.reads-readsBefore)
	}
	var rows int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM question_logs").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 2 {
		t.Errorf("質問ログが %d 行です。断った分は記録せず、2 行のはずです", rows)
	}
}
