package chat_test

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"storechat/internal/analytics"

	"storechat/internal/access"
	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	"storechat/internal/forecast"
	forecastpg "storechat/internal/forecast/postgres"
	"storechat/internal/usage"
	usagepg "storechat/internal/usage/postgres"
)

// データは e2e/fixture.sql（最終日 2026-11-30。店舗は新宿店と渋谷店。予測があるのは牛乳 1L だけ）

func guideDimensions(dimensions ...analytics.Dimension) []analytics.Dimension { return dimensions }

// T-120: ガイドの結果は、同じ条件で AI が選んだときの答えと同じ（数字も、返答文も）。
// T-128: ガイドで選べる種類が、質問カタログの集計・予測の種類と同じ範囲にある。
func TestGuideMatchesChat(t *testing.T) {
	pool := dbtest.WithFixture(t)
	sales, forecasts := analyticspg.NewSales(pool), forecastpg.NewReader(pool)
	ctx := context.Background()
	shibuya := 2

	cases := []struct {
		name    string
		request chat.GuideRequest
		tool    string
		input   string
	}{
		{"売上", chat.GuideRequest{Topic: chat.GuideSales, GroupBy: guideDimensions(analytics.Month, analytics.Store), Period: analytics.ThisMonth},
			"get_sales", `{"group_by":["month","store"],"period":"this_month"}`},
		{"売上（前の月と比べる）", chat.GuideRequest{Topic: chat.GuideSales, GroupBy: guideDimensions(analytics.Store), Compare: analytics.PreviousMonth, Period: analytics.ThisMonth},
			"get_sales", `{"group_by":["store"],"compare":"previous_month","period":"this_month"}`},
		{"売れ筋・死に筋", chat.GuideRequest{Topic: chat.GuideRanking, N: 5, Period: analytics.LastMonth},
			"get_ranking", `{"n":5,"period":"last_month"}`},
		{"在庫", chat.GuideRequest{Topic: chat.GuideInventory, Month: "last_month"},
			"get_inventory", `{"report":"turnover","month":"last_month"}`},
		{"欠品", chat.GuideRequest{Topic: chat.GuideStockouts, Month: "2026-10"},
			"get_inventory", `{"report":"stockouts","month":"2026-10"}`},
		{"客単価", chat.GuideRequest{Topic: chat.GuideSpend, Month: "last_month"},
			"get_customers", `{"report":"spend","month":"last_month"}`},
		{"リピート率", chat.GuideRequest{Topic: chat.GuideRepeat, Month: "last_month"},
			"get_customers", `{"report":"repeat","month":"last_month"}`},
		{"予測", chat.GuideRequest{Topic: chat.GuideForecast, ProductID: 101, Days: 7},
			"get_forecast", `{"product":"牛乳 1L","days":7}`},
		{"予測（店舗）", chat.GuideRequest{Topic: chat.GuideForecast, ProductID: 101, StoreID: &shibuya, Days: 28},
			"get_forecast", `{"product":"牛乳 1L","store":"渋谷店","days":28}`},
		{"予測の当たり具合", chat.GuideRequest{Topic: chat.GuideForecastAccuracy},
			"get_forecast_accuracy", `{}`},
	}

	var covered []chat.GuideTopic
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			service := chat.NewService(chat.Options{AI: &fakeAI{decision: choose(c.tool, c.input)}, Sales: sales, Forecasts: forecasts})
			want, err := service.Answer(ctx, 1, "質問")
			if err != nil {
				t.Fatal(err)
			}
			if want.Outcome != chat.Answered {
				t.Fatalf("比べる相手の答えが、答えになっていません: %s %q", want.Outcome, want.Message)
			}
			got, err := service.Guide(ctx, 1, "", c.request)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("ガイドの答えが、チャットの答えと違います\n得た: %+v\n期待: %+v", got, want)
			}
		})
		covered = append(covered, c.request.Topic)
	}

	for _, topic := range chat.GuideTopics() {
		if !slices.Contains(covered, topic) {
			t.Errorf("T-128: %s の、チャットとの照合がありません", topic)
		}
	}
}

// T-128
func TestGuideTopicsAreTheChatReports(t *testing.T) {
	want := []chat.GuideTopic{chat.GuideSales, chat.GuideRanking, chat.GuideInventory, chat.GuideStockouts,
		chat.GuideSpend, chat.GuideRepeat, chat.GuideForecast, chat.GuideForecastAccuracy}
	if got := chat.GuideTopics(); !reflect.DeepEqual(got, want) {
		t.Errorf("ガイドの種類が、質問カタログの集計・予測と同じ 8 種類になっていません: %v", got)
	}
}

// ガイドを試すための、記録と会話の記憶つきの Service。
func guideService(t *testing.T, ai chat.AI, questionsPerDay int) (*chat.Service, int, func() []string) {
	t.Helper()
	pool := dbtest.WithFixture(t)
	var userID int
	err := pool.QueryRow(context.Background(),
		"INSERT INTO users (email, sign_in) VALUES ('g@example.com', 'password') RETURNING user_id").Scan(&userID)
	if err != nil {
		t.Fatal(err)
	}
	ledger := usagepg.NewLedger(pool, usage.Limits{QuestionsPerDay: questionsPerDay, YenPerDay: 100}, time.Now)
	service := chat.NewService(chat.Options{AI: ai, Sales: analyticspg.NewSales(pool), Forecasts: forecastpg.NewReader(pool),
		Usage: ledger, Memory: ledger})
	column := func(name string) []string {
		var all []string
		if err := pool.QueryRow(context.Background(),
			"SELECT coalesce(array_agg("+name+"::text ORDER BY log_id), '{}') FROM question_logs").Scan(&all); err != nil {
			t.Fatal(err)
		}
		return all
	}
	return service, userID, func() []string {
		return append(column("via"), column("outcome")...)
	}
}

// T-122: ガイドは AI を呼ばず、利用上限に数えない。質問ログには、ガイドの印をつけて残る
func TestGuideDoesNotCallAIOrCountTowardTheLimit(t *testing.T) {
	ai := &fakeAI{decision: choose("get_sales", `{"group_by":["month"]}`)}
	service, userID, logs := guideService(t, ai, 1)
	ctx := context.Background()

	if reply, err := service.Answer(ctx, userID, "月別の売上は？"); err != nil || reply.Outcome != chat.Answered {
		t.Fatalf("チャットの 1 回目: %+v %v", reply, err)
	}
	for range 3 {
		reply, err := service.Guide(ctx, userID, "", chat.GuideRequest{
			Topic: chat.GuideSales, GroupBy: guideDimensions(analytics.Month), Period: analytics.ThisMonth})
		if err != nil || reply.Outcome != chat.Answered || reply.LogID == 0 {
			t.Fatalf("ガイドは、チャットの上限に達していても答えるはず: %+v %v", reply, err)
		}
	}
	if reply, err := service.Answer(ctx, userID, "月別の売上は？"); err != nil || reply.Outcome != chat.RefusedLimit {
		t.Errorf("チャットは上限で断るはず: %+v %v", reply, err)
	}
	if ai.calls != 1 {
		t.Errorf("AI を %d 回呼びました。呼ぶのはチャットの 1 回だけのはずです", ai.calls)
	}
	want := []string{"chat", "guide", "guide", "guide", "chat", "answered", "answered", "answered", "answered", "refused_limit"}
	if got := logs(); !reflect.DeepEqual(got, want) {
		t.Errorf("質問ログ（via と outcome）\n得た: %v\n期待: %v", got, want)
	}
}

// T-121: ガイドの答えは会話に残り、「どう計算した？」が使える
func TestGuideAnswerCanBeExplained(t *testing.T) {
	ai := &fakeAI{decision: choose("explain_calculation", `{}`)}
	service, userID, _ := guideService(t, ai, 100)
	ctx := context.Background()
	conversation := uuid.NewString()

	if _, err := service.Guide(ctx, userID, conversation, chat.GuideRequest{
		Topic: chat.GuideSales, GroupBy: guideDimensions(analytics.Store), Period: analytics.LastMonth}); err != nil {
		t.Fatal(err)
	}
	reply, err := service.AnswerIn(ctx, userID, conversation, "どう計算した？")
	if err != nil {
		t.Fatal(err)
	}
	calculation, ok := reply.Report.(chat.Calculation)
	if reply.Outcome != chat.Answered || !ok || len(calculation.Conditions) == 0 {
		t.Fatalf("ガイドの結果の計算方法を説明するはず: %+v", reply)
	}
}

// T-123: 店長のガイドは、担当の店舗だけ。リピート率と、ほかの店舗の予測は見られない
func TestGuideForManager(t *testing.T) {
	pool := dbtest.WithFixture(t)
	sales, forecasts := analyticspg.NewSales(pool), forecastpg.NewReader(pool)
	service := chat.NewService(chat.Options{AI: &fakeAI{}, Sales: sales, Forecasts: forecasts})
	manager := access.Limit(context.Background(), access.Store{ID: 1, Name: "新宿店"})
	shibuya := 2

	reply, err := service.Guide(manager, 1, "", chat.GuideRequest{
		Topic: chat.GuideSales, GroupBy: guideDimensions(analytics.Store), Period: analytics.ThisMonth})
	if err != nil || reply.Result == nil || len(reply.Result.Rows) != 1 || reply.Result.Rows[0].StoreName != "新宿店" {
		t.Errorf("担当の店舗の行だけになるはず: %+v %v", reply, err)
	}
	if _, err := service.Guide(manager, 1, "", chat.GuideRequest{Topic: chat.GuideRepeat, Month: "last_month"}); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("リピート率は、店長には見せません: %v", err)
	}
	if _, err := service.Guide(manager, 1, "", chat.GuideRequest{Topic: chat.GuideForecast, ProductID: 101, StoreID: &shibuya, Days: 7}); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("ほかの店舗の予測は、店長には見せません: %v", err)
	}
	own, err := service.Guide(manager, 1, "", chat.GuideRequest{Topic: chat.GuideForecast, ProductID: 101, Days: 7})
	if err != nil {
		t.Fatal(err)
	}
	if result, ok := own.Report.(forecast.Forecast); !ok || result.Store == nil || result.Store.Name != "新宿店" {
		t.Errorf("店舗を省いたら、担当の店舗の予測になるはず: %+v", own.Report)
	}
}

// T-125: 一覧にない値や、組み合わせが合わない条件は、実行せずに断る
func TestGuideRejectsInvalidConditions(t *testing.T) {
	pool := dbtest.WithFixture(t)
	service := chat.NewService(chat.Options{AI: &fakeAI{}, Sales: analyticspg.NewSales(pool), Forecasts: forecastpg.NewReader(pool)})
	dims := guideDimensions

	cases := map[string]chat.GuideRequest{
		"知らない種類":         {Topic: "drop"},
		"種類がない":          {},
		"切り口がない":         {Topic: chat.GuideSales, Period: analytics.ThisMonth},
		"切り口が 3 つ":       {Topic: chat.GuideSales, GroupBy: dims(analytics.Month, analytics.Store, analytics.Region), Period: analytics.ThisMonth},
		"同じ切り口":          {Topic: chat.GuideSales, GroupBy: dims(analytics.Month, analytics.Month), Period: analytics.ThisMonth},
		"知らない切り口":        {Topic: chat.GuideSales, GroupBy: dims("age"), Period: analytics.ThisMonth},
		"時間帯と商品":         {Topic: chat.GuideSales, GroupBy: dims(analytics.Hour, analytics.Product), Period: analytics.ThisMonth},
		"期間がない":          {Topic: chat.GuideSales, GroupBy: dims(analytics.Month)},
		"知らない期間":         {Topic: chat.GuideSales, GroupBy: dims(analytics.Month), Period: "last_week"},
		"比べるのに月の切り口":     {Topic: chat.GuideSales, GroupBy: dims(analytics.Month), Compare: analytics.PreviousMonth, Period: analytics.ThisMonth},
		"比べるのに 3 か月":     {Topic: chat.GuideSales, GroupBy: dims(analytics.Store), Compare: analytics.PreviousMonth, Period: analytics.Last3Months},
		"知らない比べる相手":      {Topic: chat.GuideSales, GroupBy: dims(analytics.Store), Compare: "next_year", Period: analytics.ThisMonth},
		"売れ筋に期間がない":      {Topic: chat.GuideRanking},
		"件数が一覧にない":       {Topic: chat.GuideRanking, Period: analytics.ThisMonth, N: 7},
		"月の形":            {Topic: chat.GuideInventory, Month: "2026-13"},
		"月の言い方":          {Topic: chat.GuideStockouts, Month: "next_month"},
		"在庫に切り口":         {Topic: chat.GuideInventory, GroupBy: dims(analytics.Month)},
		"客単価に期間":         {Topic: chat.GuideSpend, Period: analytics.ThisMonth},
		"予測に商品がない":       {Topic: chat.GuideForecast, Days: 7},
		"予測の日数が一覧にない":    {Topic: chat.GuideForecast, ProductID: 101, Days: 10},
		"当たり具合に条件":       {Topic: chat.GuideForecastAccuracy, ProductID: 101},
		"売上に商品の番号":       {Topic: chat.GuideSales, GroupBy: dims(analytics.Month), Period: analytics.ThisMonth, ProductID: 101},
		"予測のほかの項目（件数など）": {Topic: chat.GuideForecast, ProductID: 101, Days: 7, N: 5},
	}
	for name, request := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := service.Guide(context.Background(), 1, "", request); !errors.Is(err, chat.ErrInvalidGuide) {
				t.Errorf("ErrInvalidGuide のはず: %v", err)
			}
		})
	}

	if _, err := service.Guide(context.Background(), 1, "", chat.GuideRequest{Topic: chat.GuideForecast, ProductID: 999, Days: 7}); !errors.Is(err, chat.ErrGuideNotFound) {
		t.Errorf("T-127 見つからない商品は ErrGuideNotFound のはず: %v", err)
	}
}

// T-126: 期間の名前は、チャットと同じ期間になる（データの最終日 2026-11-30 が基準）
func TestGuidePeriodNames(t *testing.T) {
	pool := dbtest.WithFixture(t)
	service := chat.NewService(chat.Options{AI: &fakeAI{}, Sales: analyticspg.NewSales(pool)})
	last := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

	for _, period := range []analytics.RelativePeriod{analytics.ThisMonth, analytics.LastMonth, analytics.Last3Months, analytics.Last4Weeks} {
		t.Run(string(period), func(t *testing.T) {
			wantFrom, wantTo, err := analytics.ResolvePeriod(period, last)
			if err != nil {
				t.Fatal(err)
			}
			reply, err := service.Guide(context.Background(), 1, "", chat.GuideRequest{
				Topic: chat.GuideSales, GroupBy: guideDimensions(analytics.Store), Period: period})
			if err != nil || reply.Result == nil {
				t.Fatalf("答えになっていません: %+v %v", reply, err)
			}
			if !reply.Result.From.Equal(wantFrom) || !reply.Result.To.Equal(wantTo) {
				t.Errorf("期間 %s〜%s のはず: %s〜%s", wantFrom.Format(time.DateOnly), wantTo.Format(time.DateOnly),
					reply.Result.From.Format(time.DateOnly), reply.Result.To.Format(time.DateOnly))
			}
		})
	}

	// 「直近 3 か月」は、最終日の月を入れた 3 か月
	from, to, err := analytics.ResolvePeriod(analytics.Last3Months, last)
	if err != nil || from.Format(time.DateOnly) != "2026-09-01" || to.Format(time.DateOnly) != "2026-11-30" {
		t.Errorf("直近 3 か月は 2026-09-01〜2026-11-30 のはず: %v〜%v %v", from, to, err)
	}
}
