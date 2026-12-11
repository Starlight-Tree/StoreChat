package chat_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"storechat/internal/chat"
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

// T-103。厳格モードの AI は、任意の引数を定義の順にしか書けず、先に後ろのものを書くと、前のものが抜ける。
// そこで、引数は全部必須にして、書いてほしい順に定義する
func TestToolsRequireEveryArgumentInWritingOrder(t *testing.T) {
	var body []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5",
			"content":[],"stop_reason":"end_turn","usage":{"input_tokens":1,"output_tokens":1}}`)
	}))
	defer server.Close()
	t.Setenv("ANTHROPIC_BASE_URL", server.URL)
	t.Setenv("ANTHROPIC_API_KEY", "test-dummy-key")

	data := chat.DataPeriod{
		First: time.Date(2023, 12, 1, 0, 0, 0, 0, time.UTC),
		Last:  time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC),
	}
	if _, _, err := chat.NewClaude(chat.DefaultModel).Choose(context.Background(), "質問", data); err != nil {
		t.Fatal(err)
	}
	var request struct {
		Tools []struct {
			Name        string `json:"name"`
			Strict      bool   `json:"strict"`
			InputSchema struct {
				Properties json.RawMessage `json:"properties"`
				Required   []string        `json:"required"`
			} `json:"input_schema"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(body, &request); err != nil {
		t.Fatal(err)
	}

	order := map[string][]string{
		"get_sales":     {"group_by", "period", "compare", "from", "to"},
		"get_ranking":   {"period", "n", "from", "to"},
		"get_inventory": {"report", "period", "month"},
		"get_customers": {"report", "period", "month"},
		"get_forecast":  {"product", "store", "days"},
	}
	checked := 0
	for _, tool := range request.Tools {
		keys := orderedKeys(t, tool.InputSchema.Properties)
		if !tool.Strict || !slices.Equal(keys, tool.InputSchema.Required) {
			t.Errorf("%s: 引数は全部、定義の順に必須のはず。定義 %v、必須 %v", tool.Name, keys, tool.InputSchema.Required)
		}
		if want, ok := order[tool.Name]; ok {
			checked++
			if !slices.Equal(keys, want) {
				t.Errorf("%s の引数の順: %v（期待は %v）", tool.Name, keys, want)
			}
		}
	}
	if checked != len(order) {
		t.Errorf("道具が足りません: %d / %d", checked, len(order))
	}
}
