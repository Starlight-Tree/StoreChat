// fakeai は、E2E で Claude API の代わりに、決まった返事をする（docs/adr/0005-testing.md）。
// API は、環境変数 ANTHROPIC_BASE_URL でこのサーバーに向ける。待ち受けるポートは PORT。
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"
)

type reply struct {
	tool  string
	input map[string]any
}

var replies = map[string]reply{
	"月別の店舗売上を見せて": {"get_sales", map[string]any{"group_by": []string{"month", "store"}}},
	"競合店の売上は？":    {"refuse", map[string]any{"reason": "competitor_data"}},
	"明日の天気は？":     {"refuse", map[string]any{"reason": "unrelated_topic"}},
	"売上を見せて":      {"ask_clarification", map[string]any{"topic": "period_and_dimension"}},
}

// この質問には、AI が止まっているときと同じ失敗を返す
const down = "AI が止まっているときの質問"

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/messages", messages)
	server := &http.Server{Addr: "127.0.0.1:" + os.Getenv("PORT"), Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}

func messages(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Messages []struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Messages) == 0 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	last := request.Messages[len(request.Messages)-1]
	question := ""
	if len(last.Content) > 0 {
		question = last.Content[0].Text
	}

	w.Header().Set("Content-Type", "application/json")
	if question == down {
		w.Header().Set("x-should-retry", "false")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"api_error","message":"down"}}`))
		return
	}
	chosen, ok := replies[question]
	if !ok {
		chosen = reply{"refuse", map[string]any{"reason": "unintelligible"}}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{
		"id": "msg_e2e", "type": "message", "role": "assistant", "model": "claude-opus-5-5",
		"content":     []any{map[string]any{"type": "tool_use", "id": "toolu_e2e", "name": chosen.tool, "input": chosen.input}},
		"stop_reason": "tool_use", "stop_sequence": nil,
		"usage": map[string]any{"input_tokens": 1000, "output_tokens": 50},
	})
}
