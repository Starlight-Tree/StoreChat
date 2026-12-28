package http_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/chat"
	"storechat/internal/forecast"
)

// T-711: 質問で言われた店舗に絞った答えには、その店舗が store_scope に入り、会話の履歴にも残る。全店舗の答えと、店舗の数字がない結果には入らない。
// 店長の答えは、担当の店舗（docs/adr/0084-verified-questions.md）
func TestAnswersForOneStoreSayTheStore(t *testing.T) {
	shibuya := &access.Store{ID: 2, Name: "渋谷店"}
	for _, c := range []struct {
		name    string
		manager *access.Store
		reply   chat.Reply
		want    string
	}{
		{"質問で言われた店舗", nil, chat.Reply{Report: analytics.Ranking{}, Store: shibuya}, "渋谷店"},
		{"全店舗", nil, chat.Reply{Report: analytics.Ranking{}}, ""},
		{"店長", &access.Store{ID: 1, Name: "新宿店"}, chat.Reply{Report: analytics.Ranking{}}, "新宿店"},
		{"店長の、担当の店舗", shibuya, chat.Reply{Report: analytics.Ranking{}, Store: shibuya}, "渋谷店"},
		{"店舗の数字がない", nil, chat.Reply{Report: forecast.Summary{}, Store: shibuya}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFake()
			f.store = c.manager
			c.reply.Outcome, c.reply.Message, c.reply.LogID = chat.Answered, "答え", 9
			f.answer = &c.reply
			got := send(f.server(), http.MethodPost, "/chat", `{"question":"渋谷店の売れ筋は？"}`)
			for where, raw := range map[string][]byte{"返事": got.Body.Bytes(), "履歴": f.saved} {
				var body struct {
					StoreScope struct {
						StoreName string `json:"store_name"`
					} `json:"store_scope"`
				}
				if err := json.Unmarshal(raw, &body); err != nil {
					t.Fatalf("%s: %v %s", where, err, raw)
				}
				if body.StoreScope.StoreName != c.want {
					t.Errorf("%s の store_scope: %q（期待は %q）", where, body.StoreScope.StoreName, c.want)
				}
			}
		})
	}
}

// T-711: 店舗で絞った売上の、ほかの商品の候補には、その店舗が付く。付かないと、押したときに、全店舗の売上が、その店舗の売上に見える
func TestSalesChoicesKeepTheStore(t *testing.T) {
	store := 2
	for _, topic := range []chat.GuideTopic{chat.GuideSales, chat.GuideForecast} {
		f := newFake()
		f.answer = &chat.Reply{Outcome: chat.Clarify, Message: "どれを見ますか？", Choices: &chat.Choices{Items: []chat.Choice{
			{Label: "低脂肪牛乳", Request: chat.GuideRequest{Topic: topic, StoreID: &store, ProductWord: "牛乳"}}}}}
		got := send(f.server(), http.MethodPost, "/chat", `{"question":"渋谷店の牛乳の売上は？"}`)
		var body struct {
			Choices struct {
				Items []struct {
					Request struct {
						StoreID int `json:"store_id"`
					} `json:"request"`
				} `json:"items"`
			} `json:"choices"`
		}
		if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil || len(body.Choices.Items) != 1 || body.Choices.Items[0].Request.StoreID != 2 {
			t.Errorf("%s: %s %v", topic, got.Body, err)
		}
	}
}
