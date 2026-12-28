package gemini_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"storechat/internal/chat"
	"storechat/internal/chat/gemini"
)

var data = chat.DataPeriod{
	First: time.Date(2023, 12, 1, 0, 0, 0, 0, time.UTC),
	Last:  time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
}

// fake は、Gemini の偽のサーバーと、そこへつなぐ Client を作る。受けた本文は、返すポインタに入る。
func fake(t *testing.T, status int, reply string) (*gemini.Client, *[]byte) {
	t.Helper()
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, "/interactions") {
			t.Errorf("呼び先が違います: %s %s", r.Method, r.URL.Path)
		}
		if r.Header.Get("x-goog-api-key") != "test-dummy-key" {
			t.Error("キーがヘッダーにありません")
		}
		body, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, reply)
	}))
	t.Cleanup(server.Close)
	t.Setenv("GOOGLE_GEMINI_BASE_URL", server.URL)

	client, err := gemini.New(context.Background(), "test-dummy-key", gemini.DefaultModel)
	if err != nil {
		t.Fatal(err)
	}
	return client, &body
}

// interaction は、Gemini の返事。steps は、JSON の並び。
func interaction(status, steps string) string {
	return `{"id":"i1","object":"interaction","status":"` + status + `","model":"gemini-3.8-flash",
		"created":"2026-12-14T00:00:00Z","updated":"2026-12-14T00:00:00Z","steps":[` + steps + `],
		"usage":{"total_input_tokens":10,"total_output_tokens":5,"total_thought_tokens":3,"total_tokens":18}}`
}

const (
	salesCall = `{"type":"function_call","id":"c1","name":"get_sales",
		"arguments":{"group_by":["store"],"period":"last_month","compare":"none","from":"","to":""}}`
	stockCall = `{"type":"function_call","id":"c2","name":"get_inventory","arguments":{"report":"stockouts","period":"none","month":""}}`
)

// orderedKeys は、JSON のオブジェクトの名前を、書かれた順に返す。
func orderedKeys(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if _, err := decoder.Token(); err != nil { // {
		t.Fatalf("オブジェクトではありません: %s", raw)
	}
	var keys []string
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, key.(string))
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			t.Fatal(err)
		}
	}
	return keys
}

// T-206: Gemini にも同じ指示文と道具を、引数の順と必須をそのまま送り、会話を残さない指定を付ける（docs/adr/0036-gemini-local.md）
func TestGeminiSendsTheSharedInstructionsAndTools(t *testing.T) {
	client, body := fake(t, http.StatusOK, interaction("completed", ""))
	if _, _, err := client.Choose(context.Background(), "質問の文", data); err != nil {
		t.Fatal(err)
	}
	var request struct {
		Model             string          `json:"model"`
		Store             *bool           `json:"store"`
		SystemInstruction string          `json:"system_instruction"`
		Input             json.RawMessage `json:"input"`
		GenerationConfig  struct {
			ToolChoice    string `json:"tool_choice"`
			ThinkingLevel string `json:"thinking_level"`
		} `json:"generation_config"`
		Tools []struct {
			Type       string `json:"type"`
			Name       string `json:"name"`
			Parameters *struct {
				Properties json.RawMessage `json:"properties"`
				Required   []string        `json:"required"`
			} `json:"parameters"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(*body, &request); err != nil {
		t.Fatalf("%v: %s", err, *body)
	}
	if request.Store == nil || *request.Store {
		t.Errorf("会話を残さない指定（store=false）がありません: %s", *body)
	}
	if request.Model != gemini.DefaultModel || request.SystemInstruction != chat.Instructions(data) {
		t.Errorf("モデルか指示文が違います: %s", *body)
	}
	if request.GenerationConfig.ToolChoice != "auto" || request.GenerationConfig.ThinkingLevel != "low" {
		t.Errorf("generation_config = %+v", request.GenerationConfig)
	}
	if !strings.Contains(string(request.Input), "質問の文") {
		t.Errorf("質問がありません: %s", request.Input)
	}

	var names, want []string
	for _, tool := range chat.Tools() {
		want = append(want, tool.Name)
	}
	for i, tool := range request.Tools {
		names = append(names, tool.Name)
		if tool.Type != "function" {
			t.Errorf("%s: type = %q", tool.Name, tool.Type)
		}
		var order []string
		for _, argument := range chat.Tools()[i].Arguments {
			order = append(order, argument.Name)
		}
		if len(order) == 0 {
			if tool.Parameters != nil {
				t.Errorf("%s: 引数が無い道具に、parameters が付いています", tool.Name)
			}
			continue
		}
		if tool.Parameters == nil {
			t.Fatalf("%s: parameters がありません", tool.Name)
		}
		if got := orderedKeys(t, tool.Parameters.Properties); !slices.Equal(got, order) || !slices.Equal(tool.Parameters.Required, order) {
			t.Errorf("%s: properties=%v required=%v。期待は %v", tool.Name, got, tool.Parameters.Required, order)
		}
	}
	if !slices.Equal(names, want) || len(names) == 0 {
		t.Errorf("道具 = %v。期待は %v", names, want)
	}
}

// T-207: 道具を呼んだら、最初の 1 つを使う。出力のトークンには、考えた分を含める
func TestGeminiUsesTheFirstFunctionCall(t *testing.T) {
	client, _ := fake(t, http.StatusOK, interaction("requires_action", salesCall+","+stockCall))
	decision, tokens, err := client.Choose(context.Background(), "質問", data)
	if err != nil {
		t.Fatal(err)
	}
	if decision.Tool != chat.ToolSales {
		t.Errorf("Tool = %q", decision.Tool)
	}
	var input map[string]any
	if err := json.Unmarshal(decision.Input, &input); err != nil || input["period"] != "last_month" {
		t.Errorf("Input = %s（%v）", decision.Input, err)
	}
	if tokens.Model != gemini.DefaultModel || tokens.Input != 10 || tokens.Output != 8 || tokens.Unknown {
		t.Errorf("tokens = %+v", tokens)
	}
}

// T-208: 道具を呼ばなければ「選ばなかった」にし、呼び出しの失敗はエラーにする
func TestGeminiWithoutAFunctionCall(t *testing.T) {
	client, _ := fake(t, http.StatusOK, interaction("completed", `{"type":"model_output","content":[{"type":"text","text":"こんにちは"}]}`))
	decision, tokens, err := client.Choose(context.Background(), "質問", data)
	if err != nil || decision.Tool != "" || tokens.Input != 10 {
		t.Errorf("decision=%+v tokens=%+v err=%v", decision, tokens, err)
	}

	for name, reply := range map[string]struct {
		status int
		body   string
	}{
		"API が断る":       {http.StatusBadRequest, `{"error":{"code":"invalid_request","message":"bad"}}`},
		"返事が failed":    {http.StatusOK, interaction("failed", "")},
		"返事が cancelled": {http.StatusOK, interaction("cancelled", "")},
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := fake(t, reply.status, reply.body)
			decision, tokens, err := client.Choose(context.Background(), "質問", data)
			if err == nil || decision.Tool != "" || tokens != (chat.Tokens{}) {
				t.Errorf("decision=%+v tokens=%+v err=%v", decision, tokens, err)
			}
		})
	}
}

// T-209: 続きの質問は、直前の質問と集計も、質問のあとに渡す
func TestGeminiSendsThePreviousQuestion(t *testing.T) {
	client, body := fake(t, http.StatusOK, interaction("completed", ""))
	var follow chat.FollowUpAI = client
	previous := &chat.Previous{
		Question: "直前に聞いた文",
		Decision: chat.Decision{Tool: chat.ToolSales, Input: json.RawMessage(`{"period":"last_month"}`)},
	}
	if _, _, err := follow.ChooseFollowUp(context.Background(), "今の質問の文", data, previous); err != nil {
		t.Fatal(err)
	}
	var request struct {
		Input json.RawMessage `json:"input"`
	}
	if err := json.Unmarshal(*body, &request); err != nil {
		t.Fatal(err)
	}
	sent := string(request.Input)
	now, before := strings.Index(sent, "今の質問の文"), strings.Index(sent, "直前に聞いた文")
	if now < 0 || before < now {
		t.Errorf("今の質問のあとに、直前がありません: %s", sent)
	}
}

// T-626（ADR-0027）: 直前の質問に名指しがあるときは、Gemini にも、続きかどうかを答える引数を付ける
func TestGeminiIsAskedWhetherTheTargetStays(t *testing.T) {
	client, body := fake(t, http.StatusOK, interaction("completed", ""))
	previous := &chat.Previous{Question: "直前に聞いた文", Named: []string{"渋谷店"},
		Decision: chat.Decision{Tool: chat.ToolSales, Input: json.RawMessage(`{"group_by":["store"]}`)}}
	if _, _, err := client.ChooseFollowUp(context.Background(), "カテゴリ別で", data, previous); err != nil {
		t.Fatal(err)
	}
	var request struct {
		Input json.RawMessage `json:"input"`
		Tools []struct {
			Name       string `json:"name"`
			Parameters struct {
				Required []string `json:"required"`
			} `json:"parameters"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(*body, &request); err != nil {
		t.Fatal(err)
	}
	if len(request.Tools) != len(chat.Tools()) {
		t.Fatalf("道具の数が違います: %d", len(request.Tools))
	}
	for _, tool := range request.Tools {
		if len(tool.Parameters.Required) == 0 || tool.Parameters.Required[0] != "same_target" {
			t.Errorf("%s の引数: %v", tool.Name, tool.Parameters.Required)
		}
	}
	if !strings.Contains(string(request.Input), "渋谷店") {
		t.Errorf("相手の名前がありません: %s", request.Input)
	}
}
