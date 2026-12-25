package chat_test

import (
	"encoding/json"
	"os"
	"testing"

	"storechat/internal/analytics"
	"storechat/internal/chat"
)

// guideQuestionCase は、testdata/guide-questions.json の 1 行。画面のテスト（frontend/e2e/guide-question.spec.ts）と同じ表を読む。
// product は、予測する商品か、売上を絞った商品の呼び名。store は、予測の題に出る店舗（manager は、店長が店舗を選ばずに見る形。API は担当の店舗で答える）。
type guideQuestionCase struct {
	Request struct {
		Topic     string   `json:"topic"`
		GroupBy   []string `json:"group_by"`
		Period    string   `json:"period"`
		Compare   string   `json:"compare"`
		Month     string   `json:"month"`
		N         int      `json:"n"`
		ProductID int      `json:"product_id"`
		StoreID   *int     `json:"store_id"`
		Days      int      `json:"days"`

		ProductIDs  []int  `json:"product_ids"`
		ProductWord string `json:"product_word"`
	} `json:"request"`
	Product  string `json:"product"`
	Store    string `json:"store"`
	Manager  bool   `json:"manager"`
	Question string `json:"question"`
}

// T-150: API が作るガイドの質問の文が、8 種類すべてで、表と同じになる（#64）
func TestGuideQuestionMatchesTable(t *testing.T) {
	data, err := os.ReadFile("testdata/guide-questions.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []guideQuestionCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	topics := map[string]bool{}
	for _, c := range cases {
		r := c.Request
		groupBy := make([]analytics.Dimension, len(r.GroupBy))
		for i, d := range r.GroupBy {
			groupBy[i] = analytics.Dimension(d)
		}
		request := chat.GuideRequest{
			Topic:     chat.GuideTopic(r.Topic),
			GroupBy:   groupBy,
			Compare:   analytics.Comparison(r.Compare),
			Period:    analytics.RelativePeriod(r.Period),
			Month:     r.Month,
			N:         r.N,
			ProductID: r.ProductID,
			StoreID:   r.StoreID,
			Days:      r.Days,

			ProductIDs:  r.ProductIDs,
			ProductWord: r.ProductWord,
		}
		if got := chat.GuideQuestion(request, c.Store, c.Product); got != c.Question {
			t.Errorf("%+v: got %q, want %q", r, got, c.Question)
		}
		topics[r.Topic] = true
	}
	if len(topics) != 8 {
		t.Errorf("表の種類は 8 つ: got %d", len(topics))
	}
}
