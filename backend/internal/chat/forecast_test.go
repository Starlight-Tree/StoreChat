package chat_test

import (
	"context"
	"reflect"
	"slices"
	"strings"
	"testing"

	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
	"storechat/internal/forecast"
	forecastpg "storechat/internal/forecast/postgres"
)

// T-99。データは e2e/fixture.sql（予測があるのは、牛乳 1L だけ）
func TestForecastQuestions(t *testing.T) {
	pool := dbtest.WithFixture(t)
	exec := "INSERT INTO products (product_id, product_name, category_id, base_price) VALUES (103, '低脂肪牛乳 1L', 1, 180)"
	if _, err := pool.Exec(context.Background(), exec); err != nil {
		t.Fatal(err)
	}
	sales, forecasts := analyticspg.NewSales(pool), forecastpg.NewReader(pool)
	ctx := context.Background()

	ask := func(t *testing.T, tool, input string) chat.Reply {
		t.Helper()
		service := chat.NewService(chat.Options{AI: &fakeAI{decision: choose(tool, input)}, Sales: sales, Forecasts: forecasts})
		reply, err := service.Answer(ctx, 1, "質問")
		if err != nil {
			t.Fatal(err)
		}
		return reply
	}
	expect := func(t *testing.T, reply chat.Reply, outcome chat.Outcome, word string) {
		t.Helper()
		if reply.Outcome != outcome || !strings.Contains(reply.Message, word) {
			t.Errorf("%s で「%s」を含む返事のはず: %s %q", outcome, word, reply.Outcome, reply.Message)
		}
		if outcome != chat.Answered && reply.Report != nil {
			t.Error("答えていないのに結果があります")
		}
	}

	t.Run("名前がちょうど合う商品の予測を返す", func(t *testing.T) {
		reply := ask(t, "get_forecast", `{"product":"牛乳 1L"}`)
		want, err := forecasts.Get(ctx, forecast.Query{ProductID: 101, HorizonDays: 28})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(reply.Report, want) {
			t.Errorf("結果が違います: %+v", reply.Report)
		}
		expect(t, reply, chat.Answered, "牛乳 1L の、28 日先までの販売数の予測です。")
	})
	t.Run("店舗と日数を指定する", func(t *testing.T) {
		reply := ask(t, "get_forecast", `{"product":"牛乳 1L","store":"渋谷","days":7}`)
		expect(t, reply, chat.Answered, "渋谷店の牛乳 1L の、7 日先までの販売数の予測です。")
		if got, ok := reply.Report.(forecast.Forecast); !ok || got.Store == nil || len(got.Predictions) != 7 {
			t.Errorf("%+v", reply.Report)
		}
	})
	t.Run("当たり具合", func(t *testing.T) {
		reply := ask(t, "get_forecast_accuracy", `{}`)
		want, err := forecasts.Summary(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(reply.Report, want) {
			t.Errorf("結果が違います: %+v", reply.Report)
		}
		expect(t, reply, chat.Answered, "1 商品のうち 1 商品")
	})
	t.Run("28 日より先は断る", func(t *testing.T) {
		expect(t, ask(t, "get_forecast", `{"product":"牛乳 1L","days":29}`), chat.RefusedOutOfScope, "28 日先まで")
		expect(t, ask(t, "refuse", `{"reason":"forecast_too_far"}`), chat.RefusedOutOfScope, "28 日先まで")
	})
	t.Run("当てはまる商品が複数なら、聞き返す", func(t *testing.T) {
		reply := ask(t, "get_forecast", `{"product":"牛乳"}`)
		expect(t, reply, chat.Clarify, "当てはまる商品が 2 つあります")
		if !slices.Contains(choiceLabels(reply), "低脂肪牛乳 1L") {
			t.Errorf("候補: %q", choiceLabels(reply))
		}
	})
	t.Run("商品が分からなければ、聞き返す", func(t *testing.T) {
		expect(t, ask(t, "get_forecast", `{"product":""}`), chat.Clarify, "どの商品")
	})
	t.Run("商品・店舗・予測がなければ、断る", func(t *testing.T) {
		for _, input := range []string{
			`{"product":"存在しない商品"}`, `{"product":"緑茶"}`, `{"product":"牛乳 1L","store":"存在しない店"}`,
		} {
			expect(t, ask(t, "get_forecast", input), chat.RefusedNoData, "")
		}
	})
	t.Run("一覧にない指定は、実行せずに断る", func(t *testing.T) {
		expect(t, ask(t, "get_forecast", `{"product":"牛乳 1L","days":0}`), chat.RefusedOutOfScope, "")
		expect(t, ask(t, "get_forecast", `{"product":"牛乳 1L","sql":"x"}`), chat.RefusedOutOfScope, "")
	})
}

// T-230。店舗の売上の予測を聞かれて、AI が渡した名前の商品がないとき
func TestForecastUnknownProductTellsHowToAsk(t *testing.T) {
	pool := dbtest.WithFixture(t)
	service := chat.NewService(chat.Options{
		AI:    &fakeAI{decision: choose("get_forecast", `{"product":"売上","store":"新宿店","days":7}`)},
		Sales: analyticspg.NewSales(pool), Forecasts: forecastpg.NewReader(pool),
	})

	reply, err := service.Answer(context.Background(), 1, "新宿店の来週の売上を予測して")
	if err != nil {
		t.Fatal(err)
	}

	want := "予測は商品ごとです。その名前の商品は見つかりません。「牛乳の予測は？」のように聞いてください。"
	if reply.Outcome != chat.RefusedNoData || reply.Message != want || reply.Report != nil {
		t.Errorf("予測が商品ごとであることと、聞き方を返すはず: %s %q %+v", reply.Outcome, reply.Message, reply.Report)
	}
}
