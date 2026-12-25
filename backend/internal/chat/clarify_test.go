package chat_test

import (
	"context"
	"slices"
	"testing"

	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
)

// T-40
func TestSeveralMatchingProductsAreAskedAbout(t *testing.T) {
	pool := dbtest.WithFixture(t)
	_, err := pool.Exec(context.Background(), `INSERT INTO categories (category_id, category_name) VALUES (2, '菓子');
		INSERT INTO products (product_id, product_name, category_id, base_price) VALUES (103, '牛乳プリン', 2, 180)`)
	if err != nil {
		t.Fatal(err)
	}

	reply := answer(t, &fakeAI{decision: choose("get_sales", `{"product":"牛乳","group_by":[]}`)}, analyticspg.NewSales(pool))
	if reply.Outcome != chat.Clarify || reply.Result != nil {
		t.Fatalf("聞き返しになっていません: %+v", reply)
	}
	for _, name := range []string{"牛乳 1L", "牛乳プリン"} {
		if !slices.Contains(choiceLabels(reply), name) {
			t.Errorf("候補 %q がありません: %q", name, choiceLabels(reply))
		}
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

	t.Run("商品の聞き返しは、集計がするので、この道具では断る", func(t *testing.T) {
		reply := answer(t, &fakeAI{decision: choose("ask_clarification", `{"topic":"product"}`)}, sales)
		if reply.Outcome != chat.RefusedOutOfScope || reply.Result != nil {
			t.Errorf("%+v", reply)
		}
	})
}
