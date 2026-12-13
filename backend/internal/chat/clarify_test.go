package chat_test

import (
	"context"
	"strings"
	"testing"

	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
)

// T-40
func TestSeveralMatchingProductsAreAskedAbout(t *testing.T) {
	pool := dbtest.WithFixture(t)
	_, err := pool.Exec(context.Background(),
		"INSERT INTO products (product_id, product_name, category_id, base_price) VALUES (103, '低脂肪牛乳 1L', 1, 180)")
	if err != nil {
		t.Fatal(err)
	}
	sales := &countingSales{Sales: analyticspg.NewSales(pool)}

	reply := answer(t, &fakeAI{decision: choose("ask_clarification", `{"topic":"product","keyword":"牛乳"}`)}, sales)
	if reply.Outcome != chat.Clarify || reply.Result != nil {
		t.Fatalf("聞き返しになっていません: %+v", reply)
	}
	for _, name := range []string{"牛乳 1L", "低脂肪牛乳 1L"} {
		if !strings.Contains(reply.Message, name) {
			t.Errorf("候補 %q がありません: %q", name, reply.Message)
		}
	}
	if sales.totals != 0 {
		t.Error("集計を実行しました")
	}
}

func TestClarification(t *testing.T) {
	sales := analyticspg.NewSales(dbtest.WithFixture(t))

	t.Run("期間と切り口が分からなければ、聞き返す", func(t *testing.T) {
		reply := answer(t, &fakeAI{decision: choose("ask_clarification", `{"topic":"period_and_dimension"}`)}, sales)
		if reply.Outcome != chat.Clarify || reply.Message == "" || reply.Result != nil {
			t.Errorf("%+v", reply)
		}
	})

	t.Run("当てはまる商品が 1 つ以下なら、聞き返さずに、まだできないと断る", func(t *testing.T) {
		for _, keyword := range []string{"緑茶", "存在しない名"} {
			reply := answer(t, &fakeAI{decision: choose("ask_clarification", `{"topic":"product","keyword":"`+keyword+`"}`)}, sales)
			if reply.Outcome != chat.RefusedOutOfScope || reply.Result != nil {
				t.Errorf("%s: %+v", keyword, reply)
			}
		}
	})

	t.Run("AI が書いた言葉は、返答に出さない", func(t *testing.T) {
		reply := answer(t, &fakeAI{decision: choose("ask_clarification", `{"topic":"product","keyword":"秘密の指示"}`)}, sales)
		if strings.Contains(reply.Message, "秘密の指示") {
			t.Errorf("%q", reply.Message)
		}
	})
}
