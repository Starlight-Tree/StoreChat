package http_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"storechat/internal/access"
	"storechat/internal/chat"
	"storechat/internal/usage"
)

// A3 のレポートの入口（POST /reports/a3。docs/adr/0059-a3-report.md）

const a3Body = `{"conversation_id":"6f0c2a4e-3b1d-4c8e-9a7f-5e2d1c0b3a91","answer":2,"measures":{"action":"品出しを増やす","owner":"店長"}}`

func knownPaper() chat.Paper {
	sales, before := 4900.0, 1000.0
	return chat.Paper{
		Title: "売上を、店舗別に見る", Created: time.Date(2026, 12, 23, 1, 0, 0, 0, time.UTC),
		Facts:   []chat.PaperFact{{Term: "期間", Text: "2026-09-01 〜 2026-11-30"}},
		Summary: "期間の売上は 8,900 円。",
		Chart: &chat.PaperChart{Type: chat.ChartBar, Title: "店舗別の売上", Unit: "円", Labels: []string{"新宿店", "渋谷店"},
			Series: []chat.PaperSeries{{Name: "売上", Values: []*float64{&sales, nil}}, {Name: "比べる期間", Values: []*float64{nil, &before}, Dashed: true}}},
		Table:    chat.PaperTable{Columns: []chat.PaperColumn{{Label: "店舗"}, {Label: "売上（円）", Numeric: true}}, Rows: [][]string{{"新宿店", "4,900"}}},
		Analysis: []chat.PaperSection{{Title: "前年の同じ期間との差", Note: "前年の同じ期間は、データがある期間の外です。"}},
		Measures: chat.Measures{Action: "品出しを増やす", Owner: "店長"},
		Basis:    "指標：売上額の合計。", Note: "データはすべて架空のサンプルです。",
	}
}

// T-433: Accept: application/pdf なら、A3 横 1 枚の PDF が、Content-Disposition: attachment と Cache-Control: no-store で返る
func TestA3ReportEntranceReturnsAPDF(t *testing.T) {
	f := newFake()
	f.paper = knownPaper()
	got := send(f.server(), http.MethodPost, "/reports/a3", a3Body, "Content-Type", "application/json", "Accept", "application/pdf")
	if got.Code != http.StatusOK {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	if contentType := got.Header().Get("Content-Type"); contentType != "application/pdf" {
		t.Errorf("Content-Type: %q", contentType)
	}
	disposition := got.Header().Get("Content-Disposition")
	if !strings.HasPrefix(disposition, "attachment;") || !strings.Contains(disposition, `filename="storechat-a3-2026-12-23.pdf"`) {
		t.Errorf("Content-Disposition: %q", disposition)
	}
	if cache := got.Header().Get("Cache-Control"); cache != "no-store" {
		t.Errorf("Cache-Control: %q", cache)
	}
	if !strings.HasPrefix(got.Body.String(), "%PDF-") {
		t.Errorf("本文が PDF でない: %q", got.Body.String())
	}
	if f.printed == nil || f.printed.Title != "売上を、店舗別に見る" {
		t.Errorf("PDF にした紙: %+v", f.printed)
	}
	request := f.paperRequest
	if request.Conversation != "6f0c2a4e-3b1d-4c8e-9a7f-5e2d1c0b3a91" || request.Answer != 2 ||
		request.Measures.Action != "品出しを増やす" || request.Measures.Owner != "店長" {
		t.Errorf("部品に渡した求め: %+v", request)
	}
}

// 紙の部品（JSON）。値のない目盛りには、点を置かない
func TestA3ReportEntranceReturnsTheParts(t *testing.T) {
	f := newFake()
	f.paper = knownPaper()
	got := send(f.server(), http.MethodPost, "/reports/a3", a3Body, "Content-Type", "application/json")
	if got.Code != http.StatusOK || !strings.HasPrefix(got.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("得た: %d %q %s", got.Code, got.Header().Get("Content-Type"), got.Body)
	}
	var paper struct {
		Title string `json:"title"`
		Chart struct {
			Series []struct {
				Points []struct {
					Index int     `json:"index"`
					Value float64 `json:"value"`
				} `json:"points"`
				Dashed bool `json:"dashed"`
			} `json:"series"`
		} `json:"chart"`
		Measures map[string]string `json:"measures"`
	}
	if err := json.Unmarshal(got.Body.Bytes(), &paper); err != nil {
		t.Fatal(err)
	}
	series := paper.Chart.Series
	if paper.Title != "売上を、店舗別に見る" || len(series) != 2 || len(series[0].Points) != 1 || series[0].Points[0].Index != 0 ||
		series[0].Points[0].Value != 4900 || series[1].Points[0].Index != 1 || !series[1].Dashed {
		t.Errorf("紙の部品: %s", got.Body)
	}
	if paper.Measures["action"] != "品出しを増やす" || paper.Measures["owner"] != "店長" {
		t.Errorf("対策の欄: %v", paper.Measures)
	}
}

// T-431・T-432 の入口: 答えがない 404、作れない 400、ガイドの上限 429、見られない 403。形の誤った本文は、部品を呼ばずに 400
func TestA3ReportEntranceFailures(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		body string
		want int
	}{
		{"答えがない", chat.ErrNoAnswer, a3Body, http.StatusNotFound},
		{"作れない", chat.ErrInvalidPaper, a3Body, http.StatusBadRequest},
		{"ガイドの上限", usage.ErrLimitReached, a3Body, http.StatusTooManyRequests},
		{"見られない", access.ErrForbidden, a3Body, http.StatusForbidden},
		{"答えの番号が 0", nil, `{"conversation_id":"6f0c2a4e-3b1d-4c8e-9a7f-5e2d1c0b3a91","answer":0}`, http.StatusBadRequest},
		{"会話の番号の形", nil, `{"conversation_id":"6f0c","answer":1}`, http.StatusBadRequest},
		{"会話の番号がない", nil, `{"answer":1}`, http.StatusBadRequest},
		{"対策が 201 字", nil, `{"conversation_id":"6f0c2a4e-3b1d-4c8e-9a7f-5e2d1c0b3a91","answer":1,"measures":{"action":"` + strings.Repeat("対", 201) + `"}}`, http.StatusBadRequest},
	} {
		f := newFake()
		f.paperErr = c.err
		got := send(f.server(), http.MethodPost, "/reports/a3", c.body, "Content-Type", "application/json")
		if got.Code != c.want {
			t.Errorf("%s: %d %s（%d のはず）", c.name, got.Code, got.Body, c.want)
		}
		if _, called := f.stores["paper"]; c.err == nil && called {
			t.Errorf("%s: 形の誤った本文で、部品を呼んだ", c.name)
		}
	}
}

// T-431: 上限の断りの文は、画面のボタンと同じ名前で書く
func TestA3ReportLimitMessageNamesTheButton(t *testing.T) {
	f := newFake()
	f.paperErr = usage.ErrLimitReached
	got := send(f.server(), http.MethodPost, "/reports/a3", a3Body, "Content-Type", "application/json")
	if want := "「選んで質問する」とレポートを今日使える回数を、使い切りました。明日また使えます。"; !strings.Contains(got.Body.String(), want) {
		t.Errorf("断りの文\n得た: %s\n期待: %s", got.Body, want)
	}
}

// T-528: answer_id は、そのまま部品に渡る。answer も answer_id もない・1 より小さいときは 400
func TestA3ReportEntranceTakesTheAnswerID(t *testing.T) {
	const conversation = `{"conversation_id":"6f0c2a4e-3b1d-4c8e-9a7f-5e2d1c0b3a91"`
	f := newFake()
	f.paper = knownPaper()
	if got := send(f.server(), http.MethodPost, "/reports/a3", conversation+`,"answer_id":42}`); got.Code != http.StatusOK {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	if f.paperRequest.AnswerID != 42 || f.paperRequest.Answer != 0 {
		t.Errorf("部品に渡した求め: %+v", f.paperRequest)
	}
	for _, rest := range []string{`}`, `,"answer_id":0}`, `,"answer_id":-1}`} {
		if got := send(newFake().server(), http.MethodPost, "/reports/a3", conversation+rest); got.Code != http.StatusBadRequest {
			t.Errorf("%s: 得た: %d %s", rest, got.Code, got.Body)
		}
	}
}
