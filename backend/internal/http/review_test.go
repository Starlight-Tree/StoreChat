package http_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"storechat/internal/access"
	"storechat/internal/usage"
)

// 調べた質問の一覧と採用の入口（docs/adr/0075-adopted-queries.md）

const reviewer = "a@example.com" // にせの Cookie の人

func explorationReply(sql string, columns string) []byte {
	return []byte(`{"conversation_id":"6f0c2a4e-3b1d-4c8e-9a7f-5e2d1c0b3a91","outcome":"answered","message":"m","result":{"kind":"exploration",
		"period":{"from":"2026-11-01","to":"2026-11-30"},"columns":[` + columns + `],"rows":[["飲料","2.82"]],"truncated":false,"sql":"` + sql + `"}}`)
}

const twoColumns = `{"name":"カテゴリ","type":"text"},{"name":"欠品率","type":"number"}`

func reviewFake() *fake {
	f := newFake()
	f.reviewers = reviewer
	at := time.Date(2026, 12, 27, 10, 24, 0, 0, time.UTC)
	f.explorations = []usage.Exploration{
		{ID: 42, Question: "欠品率は？", ExploredAt: at, Review: usage.ReviewPending, Reply: explorationReply("SELECT 1 WHERE d BETWEEN '2026-11-01' AND '2026-11-30'", twoColumns)},
		{ID: 41, Question: "2 年を比べて", ExploredAt: at, Review: usage.ReviewRejected,
			Reply: explorationReply("SELECT 1", `{"name":"期間の初め","type":"text"},{"name":"期間の終わり","type":"text"}`)},
	}
	return f
}

func review(f *fake, id, body string) (int, string) {
	got := send(f.server(), http.MethodPut, "/explorations/"+id+"/review", body, "Content-Type", "application/json")
	return got.Code, strings.TrimSpace(got.Body.String())
}

// T-592: 一覧と採用は、決めたメールアドレスの本部の人だけ。断ったら、部品を呼ばない
func TestOnlyReviewersCanSeeAndReviewExplorations(t *testing.T) {
	for _, c := range []struct {
		name      string
		reviewers string
		store     *access.Store
		status    int
	}{
		{"決めた人", "someone@example.com, " + reviewer, nil, http.StatusOK},
		{"ほかの本部", "someone@example.com", nil, http.StatusForbidden},
		{"設定が空", "", nil, http.StatusForbidden},
		{"並べた店長", reviewer, &access.Store{ID: 3, Name: "新宿店"}, http.StatusForbidden},
	} {
		f := reviewFake()
		f.reviewers, f.store = c.reviewers, c.store
		got := send(f.server(), http.MethodGet, "/explorations", "")
		_, called := f.stores["explorations"]
		if got.Code != c.status || called != (c.status == http.StatusOK) {
			t.Errorf("%s・一覧: %d（呼んだか %v）%s", c.name, got.Code, called, got.Body)
		}
		want := http.StatusNoContent
		if c.status != http.StatusOK {
			want = c.status
			if !strings.Contains(got.Body.String(), `"code":"forbidden"`) || strings.Contains(got.Body.String(), "欠品率") {
				t.Errorf("%s・断りの本文: %s", c.name, got.Body)
			}
		}
		if status, body := review(f, "42", `{"review":"adopted"}`); status != want || (len(f.reviewed) == 1) != (want == http.StatusNoContent) {
			t.Errorf("%s・採用: %d %s %v", c.name, status, body, f.reviewed)
		}
	}
}

// T-592: ログインの応答に、採用できる人かが入る。画面のメニューに使う
func TestLoginTellsWhetherTheUserCanReview(t *testing.T) {
	for _, c := range []struct {
		reviewers string
		store     *access.Store
		want      bool
	}{{reviewer, nil, true}, {"someone@example.com", nil, false}, {"", nil, false}, {reviewer, &access.Store{ID: 3, Name: "新宿店"}, false}} {
		f := newFake()
		f.reviewers, f.store = c.reviewers, c.store
		got := send(f.server(), http.MethodPost, "/login", `{"id_token":"t"}`, "Content-Type", "application/json")
		if got.Code != http.StatusOK || !strings.Contains(got.Body.String(), fmt.Sprintf(`"can_review":%v`, c.want)) {
			t.Errorf("%q %v: %d %s", c.reviewers, c.store, got.Code, got.Body)
		}
	}
}

// T-593: 一覧は、質問・調べた日時・見たかどうか・答えと、採用できない理由を返す。聞いた人は返さない
func TestExplorationListIsReturnedAsTheSpecSays(t *testing.T) {
	got := send(reviewFake().server(), http.MethodGet, "/explorations", "")
	var body struct{ Explorations []map[string]any }
	if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil || got.Code != http.StatusOK || len(body.Explorations) != 2 {
		t.Fatalf("得た: %d %s %v", got.Code, got.Body, err)
	}
	first, second := body.Explorations[0], body.Explorations[1]
	if first["answer_id"] != 42.0 || first["question"] != "欠品率は？" || first["explored_at"] != "2026-12-27T10:24:00Z" || first["review"] != "pending" ||
		first["result"].(map[string]any)["kind"] != "exploration" || first["blocked_reason"] != nil {
		t.Errorf("1 件目: %v", first)
	}
	if second["review"] != "rejected" || !strings.Contains(fmt.Sprint(second["blocked_reason"]), "行ごとに期間が違う") {
		t.Errorf("2 件目: %v", second)
	}
	if strings.Contains(got.Body.String(), "@example.com") || strings.Contains(got.Body.String(), "conversation_id") {
		t.Errorf("聞いた人と会話の番号は返さないはず: %s", got.Body)
	}
	empty := newFake()
	empty.reviewers = reviewer
	if got := send(empty.server(), http.MethodGet, "/explorations", ""); strings.TrimSpace(got.Body.String()) != `{"explorations":[]}` {
		t.Errorf("何も無いとき: %s", got.Body)
	}
}

// T-592・T-598: 採用は、期間を入れ替えた SQL と、採用した人を渡す。採用できない・見つからない・多すぎるは、決まった状態で返す
func TestReviewEntrance(t *testing.T) {
	for _, c := range []struct {
		name, id, body string
		err            error
		status         int
		code           string
		reviewed       []string
	}{
		{"採用", "42", `{"review":"adopted"}`, nil, http.StatusNoContent, "", []string{"adopt 42 SELECT 1 WHERE d BETWEEN @period_start AND @period_end 7"}},
		{"使わない", "42", `{"review":"rejected"}`, nil, http.StatusNoContent, "", []string{"reject 42"}},
		{"戻す", "42", `{"review":"pending"}`, nil, http.StatusNoContent, "", []string{"reopen 42"}},
		{"採用できない SQL", "41", `{"review":"adopted"}`, nil, http.StatusConflict, "conflict", nil},
		{"50 件を超える", "42", `{"review":"adopted"}`, usage.ErrTooManyAdopted, http.StatusConflict, "conflict", []string{"adopt 42 SELECT 1 WHERE d BETWEEN @period_start AND @period_end 7"}},
		{"ない番号の採用", "99", `{"review":"adopted"}`, nil, http.StatusNotFound, "not_found", nil},
		{"ない番号を使わない", "99", `{"review":"rejected"}`, usage.ErrNoQuestion, http.StatusNotFound, "not_found", []string{"reject 99"}},
		{"知らない値", "42", `{"review":"maybe"}`, nil, http.StatusBadRequest, "invalid_request", nil},
		{"本文が無い", "42", ``, nil, http.StatusBadRequest, "invalid_request", nil},
		{"番号でない", "abc", `{"review":"adopted"}`, nil, http.StatusBadRequest, "invalid_request", nil},
		{"番号が 0", "0", `{"review":"rejected"}`, nil, http.StatusBadRequest, "invalid_request", nil},
		{"想定外の失敗", "42", `{"review":"rejected"}`, errors.New("db is down"), http.StatusInternalServerError, "internal", []string{"reject 42"}},
	} {
		f := reviewFake()
		f.reviewErr = c.err
		status, body := review(f, c.id, c.body)
		if status != c.status || (c.code != "" && !strings.Contains(body, `"code":"`+c.code+`"`)) || strings.Contains(body, "db is") {
			t.Errorf("%s: %d %s", c.name, status, body)
		}
		if !reflect.DeepEqual(f.reviewed, c.reviewed) {
			t.Errorf("%s: 部品に渡したもの: %v", c.name, f.reviewed)
		}
	}
}
