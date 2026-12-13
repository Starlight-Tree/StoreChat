package chat_test

import (
	"context"
	"fmt"
	"testing"

	"storechat/internal/analytics"

	analyticspg "storechat/internal/analytics/postgres"
	"storechat/internal/chat"
	"storechat/internal/dbtest"
)

// 売上の集計が、結果が多すぎると返す（ほかの集計は、そのまま）
type tooManyRowsSales struct{ *analyticspg.Sales }

func (tooManyRowsSales) Total(context.Context, analytics.Query) (analytics.Result, error) {
	return analytics.Result{}, fmt.Errorf("売上を集計できません: %w", analytics.ErrTooManyRows)
}

// T-159: 結果が多すぎる売上の集計は、質問でもガイドでも、聞き返しとして同じ文で返す（docs/adr/0024-result-row-limit.md）
func TestTooManyRowsAsksToNarrow(t *testing.T) {
	sales := tooManyRowsSales{analyticspg.NewSales(dbtest.WithFixture(t))}
	const want = "結果が多すぎます。期間か、分け方を絞ってください。"

	t.Run("T-159 文章の質問", func(t *testing.T) {
		reply := answer(t, &fakeAI{decision: choose("get_sales", `{"group_by":["month","store","product"]}`)}, sales)
		if reply.Outcome != chat.Clarify || reply.Message != want || reply.Result != nil {
			t.Errorf("聞き返しのはずです: %+v", reply)
		}
	})

	t.Run("T-159 ガイド", func(t *testing.T) {
		reply, err := chat.NewService(chat.Options{Sales: sales}).Guide(context.Background(), 1, "", chat.GuideRequest{
			Topic: chat.GuideSales, GroupBy: guideDimensions(analytics.Month, analytics.Product), Period: analytics.ThisMonth})
		if err != nil {
			t.Fatal(err)
		}
		if reply.Outcome != chat.Clarify || reply.Message != want || reply.Result != nil {
			t.Errorf("聞き返しのはずです: %+v", reply)
		}
	})
}
