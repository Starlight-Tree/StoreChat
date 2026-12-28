package claude_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"storechat/internal/chat"
	"storechat/internal/chat/claude"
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
	if _, _, err := claude.New(claude.DefaultModel).Choose(context.Background(), "質問", data); err != nil {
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
		"get_sales":     {"product", "store", "group_by", "period", "compare", "from", "to"},
		"get_ranking":   {"store", "period", "n", "from", "to"},
		"get_inventory": {"report", "store", "period", "month"},
		"get_customers": {"report", "store", "period", "month"},
		"get_forecast":  {"product", "store", "days"},
		// T-657
		"get_event_deadlines": {"event", "store"},
		// T-688
		"get_stockout_risk": {"view", "store"},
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

// T-164: 続きの質問では、質問のあとの別の文のかたまりに、直前の質問と集計が付く。直前がなければ、質問だけ（docs/adr/0027-follow-up-context.md）
func TestClaudeSendsThePreviousQuestionAfterTheQuestion(t *testing.T) {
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
	client := claude.New(claude.DefaultModel)

	// 送った質問のあとの文のかたまりと、指示文を読む
	send := func(previous *chat.Previous) (blocks []string, system string) {
		t.Helper()
		if _, _, err := client.ChooseFollowUp(context.Background(), "先月は？", data, previous); err != nil {
			t.Fatal(err)
		}
		var request struct {
			System []struct {
				Text string `json:"text"`
			} `json:"system"`
			Messages []struct {
				Role    string `json:"role"`
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"messages"`
		}
		if err := json.Unmarshal(body, &request); err != nil {
			t.Fatal(err)
		}
		if len(request.Messages) != 1 || request.Messages[0].Role != "user" || len(request.System) != 1 {
			t.Fatalf("送った内容が想定と違います: %s", body)
		}
		for _, block := range request.Messages[0].Content {
			blocks = append(blocks, block.Text)
		}
		return blocks, request.System[0].Text
	}

	blocks, system := send(nil)
	if len(blocks) != 1 || blocks[0] != "先月は？" {
		t.Errorf("直前がなければ、質問だけのはずです: %q", blocks)
	}
	if !strings.Contains(system, "## 続きの質問") {
		t.Error("指示文に、続きの質問の節がありません")
	}

	previous := &chat.Previous{Question: "月別の店舗売上を見せて",
		Decision: chat.Decision{Tool: "get_sales", Input: json.RawMessage(`{"group_by":["month","store"]}`)}}
	blocks, _ = send(previous)
	if len(blocks) != 2 || blocks[0] != "先月は？" {
		t.Fatalf("質問が最初のかたまり、直前が 2 つ目のはずです: %q", blocks)
	}
	for _, want := range []string{"直前の質問: 月別の店舗売上を見せて\n", `直前の集計: get_sales {"group_by":["month","store"]}`} {
		if !strings.Contains(blocks[1], want) {
			t.Errorf("直前のかたまりに %q がありません: %q", want, blocks[1])
		}
	}
}

// T-626（ADR-0027）: 直前の質問に名指しがあるときだけ、続きかどうかを答える引数 same_target を、どの道具にも先頭の必須で付け、相手の名前を渡す
func TestClaudeIsAskedWhetherTheTargetStays(t *testing.T) {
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

	for _, named := range [][]string{nil, {"渋谷店", "牛乳 1L"}} {
		previous := &chat.Previous{Question: "直前に聞いた文", Named: named,
			Decision: chat.Decision{Tool: chat.ToolSales, Input: json.RawMessage(`{"group_by":["store"]}`)}}
		if _, _, err := claude.New(claude.DefaultModel).ChooseFollowUp(context.Background(), "カテゴリ別で", data, previous); err != nil {
			t.Fatal(err)
		}
		var request struct {
			Messages []struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"messages"`
			Tools []struct {
				Name        string `json:"name"`
				InputSchema struct {
					Properties json.RawMessage `json:"properties"`
					Required   []string        `json:"required"`
				} `json:"input_schema"`
			} `json:"tools"`
		}
		if err := json.Unmarshal(body, &request); err != nil {
			t.Fatal(err)
		}
		if len(request.Tools) != len(chat.Tools()) {
			t.Fatalf("道具の数が違います: %d", len(request.Tools))
		}
		for _, tool := range request.Tools {
			first := len(tool.InputSchema.Required) > 0 && tool.InputSchema.Required[0] == "same_target" &&
				orderedKeys(t, tool.InputSchema.Properties)[0] == "same_target"
			if first != (named != nil) {
				t.Errorf("名指し %q の %s の引数: %v", named, tool.Name, tool.InputSchema.Required)
			}
		}
		if text := request.Messages[0].Content[1].Text; strings.Contains(text, "渋谷店、牛乳 1L") != (named != nil) {
			t.Errorf("名指し %q の、直前のかたまり: %q", named, text)
		}
	}
}

// T-205: 指示文と道具の定義を chat に移しても、Claude に送る内容は 1 文字も変わらない（docs/adr/0036-gemini-local.md）。
// 内容を変えるときは、UPDATE_GOLDEN=1 を付けて流し、testdata の差を確かめる
func TestClaudeRequestIsUnchanged(t *testing.T) {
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
	previous := &chat.Previous{
		Question: "先月の売上は？",
		Decision: chat.Decision{Tool: chat.ToolSales, Input: json.RawMessage(`{"period":"last_month"}`)},
	}
	if _, _, err := claude.New(claude.DefaultModel).ChooseFollowUp(context.Background(), "店舗別にして", data, previous); err != nil {
		t.Fatal(err)
	}
	var got bytes.Buffer
	if err := json.Indent(&got, body, "", "  "); err != nil {
		t.Fatal(err)
	}
	got.WriteByte('\n')

	const path = "testdata/request.json"
	if os.Getenv("UPDATE_GOLDEN") == "1" {
		if err := os.WriteFile(path, got.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Errorf("Claude に送る内容が、%s と違います:\n%s", path, got.String())
	}
}
