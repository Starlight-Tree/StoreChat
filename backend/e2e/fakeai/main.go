// fakeai は、E2E で Claude API と、BigQuery の会話型分析（docs/adr/0072-bigquery-fallback.md）の代わりに、決まった返事をする（docs/adr/0005-testing.md）。
// API は、環境変数 ANTHROPIC_BASE_URL と DATA_AGENT_BASE_URL でこのサーバーに向ける。待ち受けるポートは PORT。
// 待ち受けるアドレスは HOST（既定は 127.0.0.1。コンテナで動かすときは 0.0.0.0）。
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

type reply struct {
	tool  string
	input map[string]any
}

var replies = map[string]reply{
	"月別の店舗売上を見せて":     {"get_sales", map[string]any{"group_by": []string{"month", "store"}}},
	"毎月の、店ごとの売上を表にして": {"get_sales", map[string]any{"group_by": []string{"month", "store"}}},
	"月別の店舗売上を表示して":    {"get_sales", map[string]any{"group_by": []string{"month", "store"}}},
	"競合店の売上は？":        {"refuse", map[string]any{"reason": "competitor_data"}},
	"明日の天気は？":         {"refuse", map[string]any{"reason": "unrelated_topic"}},
	"こんにちは":           {"refuse", map[string]any{"reason": "greeting"}},
	"売上を見せて":          {"ask_clarification", map[string]any{"topic": "period_and_dimension"}},

	// 質問カタログの、Stage 5 の質問
	"今月の時間帯別の売上は、先月と比べてどう？": {"get_sales", map[string]any{
		"group_by": []string{"hour"}, "period": "this_month", "compare": "previous_month"}},
	"今月の地域別・店舗別の売上を、カテゴリごとに見せて": {"get_sales", map[string]any{
		"group_by": []string{"region", "store", "category"}, "period": "this_month"}},
	"直近 4 週の地域別の売上は？":         {"get_sales", map[string]any{"group_by": []string{"region"}, "period": "last_4_weeks"}},
	"去年の同じ月と比べた、店舗ごとの売上は？":    {"get_sales", map[string]any{"group_by": []string{"store"}, "compare": "previous_year"}},
	"先月の売れ筋と死に筋の上位 10 件を教えて":  {"get_ranking", map[string]any{"n": 10, "period": "last_month"}},
	"先月の店舗ごとの在庫回転率は？":         {"get_inventory", map[string]any{"report": "turnover", "month": "last_month"}},
	"欠品が多い商品を教えて":             {"get_inventory", map[string]any{"report": "stockouts"}},
	"先月の客単価を、店舗ごとに教えて":        {"get_customers", map[string]any{"report": "spend", "month": "last_month"}},
	"リピート客の割合は、地域ごとにどう違う？":    {"get_customers", map[string]any{"report": "repeat"}},
	"牛乳の、これから 4 週間の売上の予測を見せて": {"get_forecast", map[string]any{"product": "牛乳", "days": 28}},
	"予測は、過去どのくらい当たっている？":      {"get_forecast_accuracy", map[string]any{}},
	"来年の売上の予測を見せて":            {"refuse", map[string]any{"reason": "forecast_too_far"}},
	"どう計算した？":                 {"explain_calculation", map[string]any{}},
	explorable:                {"refuse", map[string]any{"reason": "unsupported_analysis"}},
	unexplorable:              {"refuse", map[string]any{"reason": "unsupported_analysis"}},
	"商品ごとの売上を見せて":             {"get_sales", map[string]any{"group_by": []string{"product"}}},
	"牛乳の売上は？":                 {"get_sales", map[string]any{"product": "牛乳", "group_by": []string{}}},
	"新宿店の牛乳の、明日の予測を見せて":       {"get_forecast", map[string]any{"product": "牛乳", "store": "新宿店", "days": 1}},
	"渋谷店の牛乳の、明日の予測を見せて":       {"get_forecast", map[string]any{"product": "牛乳", "store": "渋谷店", "days": 1}},
}

// 用意した集計で答えられない質問。explorable は、調べる AI が表を返し、unexplorable は、表を返さない
const (
	explorable   = "店舗の立地ごとの、今月の客単価は？"
	unexplorable = "調べても答えられない質問"
)

// この質問には、AI が止まっているときと同じ失敗を返す
const down = "AI が止まっているときの質問"

// 続きの質問（docs/adr/0027-follow-up-context.md）。直前の集計は、質問のあとの文のかたまりに
// 「直前の集計: <道具> <引数の JSON>」の行で渡る。渡っていれば、その引数の期間だけを先月にする
const followUp = "先月は？"

const previousPrefix = "直前の集計: "

func followUpReply(context string) reply {
	for line := range strings.SplitSeq(context, "\n") {
		rest, ok := strings.CutPrefix(line, previousPrefix)
		if !ok {
			continue
		}
		tool, raw, _ := strings.Cut(rest, " ")
		input := map[string]any{}
		if tool == "get_sales" && json.Unmarshal([]byte(raw), &input) == nil {
			input["period"] = "last_month"
			return reply{"get_sales", input}
		}
	}
	return reply{"ask_clarification", map[string]any{"topic": "period_and_dimension"}}
}

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/messages", messages)
	mux.HandleFunc("POST /v1/projects/e2e/locations/asia-northeast1:chat", explore)
	host := os.Getenv("HOST")
	if host == "" {
		host = "127.0.0.1"
	}
	server := &http.Server{Addr: host + ":" + os.Getenv("PORT"), Handler: mux, ReadHeaderTimeout: 5 * time.Second}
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
	question, context := "", ""
	for i, block := range last.Content {
		if i == 0 {
			question = block.Text
		} else {
			context += block.Text + "\n"
		}
	}

	w.Header().Set("Content-Type", "application/json")
	if question == down {
		w.Header().Set("x-should-retry", "false")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"type":"error","error":{"type":"api_error","message":"down"}}`))
		return
	}
	chosen, ok := replies[question]
	if question == followUp {
		chosen, ok = followUpReply(context), true
	}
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

// explore は、調べる AI の代わり。本物と同じ形で、SQL と表を返す
func explore(w http.ResponseWriter, r *http.Request) {
	var request struct {
		Messages []struct {
			UserMessage struct {
				Text string `json:"text"`
			} `json:"userMessage"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Messages) != 1 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if !strings.HasPrefix(request.Messages[0].UserMessage.Text, explorable+"\n") {
		_, _ = w.Write([]byte(`[{"systemMessage":{"text":{"parts":["答えられません。"],"textType":"FINAL_RESPONSE"}}}]`))
		return
	}
	field := func(name, kind string) map[string]any { return map[string]any{"name": name, "type": kind} }
	row := func(location string, spend float64) map[string]any {
		return map[string]any{"period_start": "2026-11-01", "period_end": "2026-11-30", "立地": location, "客単価": spend}
	}
	system := func(data map[string]any) map[string]any {
		return map[string]any{"systemMessage": map[string]any{"data": data}}
	}
	_ = json.NewEncoder(w).Encode([]any{
		system(map[string]any{"generatedSql": "SELECT location_type AS `立地` FROM stores"}),
		system(map[string]any{"result": map[string]any{
			"data": []any{row("駅前", 1312.7), row("郊外", 1545.7)},
			"schema": map[string]any{"fields": []any{
				field("period_start", "DATE"), field("period_end", "DATE"), field("立地", "STRING"), field("客単価", "FLOAT")}},
		}}),
	})
}
