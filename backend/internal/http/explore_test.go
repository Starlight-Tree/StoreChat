package http_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"storechat/internal/access"
	"storechat/internal/chat"
	"storechat/internal/usage"
)

// 用意した集計で答えられない質問を調べる入口（POST /chat/explore。docs/adr/0072-bigquery-fallback.md）

const exploreBody = `{"conversation_id":"6f0c2a4e-3b1d-4c8e-9a7f-5e2d1c0b3a91","answer_id":42}`

func postExplore(f *fake, body string) (status int, answer map[string]any, raw string) {
	got := send(f.server(), http.MethodPost, "/chat/explore", body, "Content-Type", "application/json")
	_ = json.Unmarshal(got.Body.Bytes(), &answer)
	return got.Code, answer, got.Body.String()
}

// T-577: 調べた表・期間・SQL が、断りと同じ番号の答えとして返り、会話の履歴に残る
func TestExploreEntranceReturnsTheTable(t *testing.T) {
	f := newFake()
	f.explored = chat.Reply{Outcome: chat.Answered, Message: "確かめていない答えです。", LogID: 42, Report: chat.Exploration{
		From: time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), SQL: "SELECT 1",
		Columns: []chat.ExploredColumn{{Name: "立地", Kind: chat.TextColumn}, {Name: "客単価", Kind: chat.NumberColumn}},
		Rows:    [][]string{{"station", "1312.7"}}, Truncated: true,
	}}
	status, answer, raw := postExplore(f, exploreBody)
	if status != http.StatusOK {
		t.Fatalf("得た: %d %s", status, raw)
	}
	want := `map[columns:[map[name:立地 type:text] map[name:客単価 type:number]] kind:exploration period:map[from:2026-11-01 to:2026-11-30] rows:[[station 1312.7]] sql:SELECT 1 truncated:true]`
	if got := fmt.Sprint(answer["result"]); got != want {
		t.Errorf("結果\n得た: %s\n期待: %s", got, want)
	}
	if answer["outcome"] != "answered" || answer["answer_id"] != 42.0 || answer["conversation_id"] != "6f0c2a4e-3b1d-4c8e-9a7f-5e2d1c0b3a91" {
		t.Errorf("答え: %s", raw)
	}
	if _, exists := answer["can_explore"]; exists {
		t.Errorf("調べた答えに、印は付かないはず: %s", raw)
	}
	if f.exploredID != 42 || f.exploredIn != "6f0c2a4e-3b1d-4c8e-9a7f-5e2d1c0b3a91" || f.users["Explore"] != userID {
		t.Errorf("渡した求め: %d %s %v", f.exploredID, f.exploredIn, f.users)
	}
	if f.savedID != 42 || !strings.Contains(string(f.saved), `"kind":"exploration"`) {
		t.Errorf("会話の履歴に残した答え: %d %s", f.savedID, f.saved)
	}
}

// T-577: 失敗は、決まった状態で返す。理由（SQL など）は、本文に出さない
func TestExploreEntranceErrors(t *testing.T) {
	for _, c := range []struct {
		name   string
		err    error
		store  *access.Store
		body   string
		status int
		code   string
	}{
		{"調べられなかった", fmt.Errorf("%w: SELECT secret", chat.ErrNotExplored), nil, exploreBody, http.StatusBadGateway, "ai_unavailable"},
		{"質問が無い", usage.ErrNoQuestion, nil, exploreBody, http.StatusNotFound, "not_found"},
		{"店長", nil, &access.Store{ID: 1, Name: "新宿店"}, exploreBody, http.StatusForbidden, "forbidden"},
		{"想定外の失敗", errors.New("db is down"), nil, exploreBody, http.StatusInternalServerError, "internal"},
		{"番号が 0", nil, nil, strings.Replace(exploreBody, "42", "0", 1), http.StatusBadRequest, "invalid_request"},
		{"番号が無い", nil, nil, `{"conversation_id":"6f0c2a4e-3b1d-4c8e-9a7f-5e2d1c0b3a91"}`, http.StatusBadRequest, "invalid_request"},
		{"会話が無い", nil, nil, `{"answer_id":42}`, http.StatusBadRequest, "invalid_request"},
	} {
		f := newFake()
		f.exploreErr, f.store = c.err, c.store
		status, answer, raw := postExplore(f, c.body)
		if status != c.status || answer["code"] != c.code || strings.Contains(raw, "SELECT") || strings.Contains(raw, "db is") {
			t.Errorf("%s: %d %s", c.name, status, raw)
		}
		if f.savedID != 0 {
			t.Errorf("%s: 失敗を、会話の履歴に残しました", c.name)
		}
	}
}
