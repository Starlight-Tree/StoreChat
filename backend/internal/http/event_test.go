package http_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/chat"
)

// T-644: 行事の発注の期限の入口（docs/adr/0079-event-order-deadline.md）。担当の店舗の制限と店舗の指定を渡し、行を仕様の名前で返す
func TestEventEntranceReturnsTheRows(t *testing.T) {
	f := newFake()
	f.store = &access.Store{ID: 3, Name: "新宿店"}
	f.events = analytics.EventReport{AsOf: day("2026-11-30"), Rows: []analytics.EventRow{{
		EventName: "クリスマス", EventDate: day("2026-12-24"), StoreID: 3, StoreName: "新宿店", ProductID: 205, ProductName: "クリスマスケーキ",
		Delivery: day("2026-12-22"), OrderBy: day("2026-12-15"), DaysLeft: 15, Needed: 62.4, Stock: 2, OnOrder: 10, Shortfall: 51,
	}}}
	got := send(f.server(), http.MethodGet, "/inventory/event-deadlines?store_id=3", "")
	if store := f.stores["events"]; got.Code != http.StatusOK || store == nil || *store != 3 || f.eventsStore == nil || *f.eventsStore != 3 {
		t.Fatalf("得た: %d %s（担当 %v、指定 %v）", got.Code, got.Body, store, f.eventsStore)
	}
	var body, want any
	if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(`{"kind":"event_deadlines","as_of":"2026-11-30","rows":[{"event_name":"クリスマス","event_date":"2026-12-24","store_id":3,"store_name":"新宿店",
		"product_id":205,"product_name":"クリスマスケーキ","delivery":"2026-12-22","order_by":"2026-12-15","days_left":15,"overdue":false,
		"needed":62.4,"stock":2,"on_order":10,"shortfall":51}]}`), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(body, want) {
		t.Errorf("得た: %s", got.Body)
	}

	// 行事が無いときは、空の並び（null にしない）
	if got := send(newFake().server(), http.MethodGet, "/inventory/event-deadlines", ""); got.Code != http.StatusOK || !strings.Contains(got.Body.String(), `"rows":[]`) {
		t.Errorf("行事が無いとき: %d %s", got.Code, got.Body)
	}
}

// T-644: 形の誤った店舗は 400 で、部品を呼ばない。ほかの店舗は 403、出せないときは 404
func TestEventEntranceAnswersWithTheSpecifiedErrors(t *testing.T) {
	for _, c := range []struct {
		target, code string
		err          error
		status       int
	}{
		{"/inventory/event-deadlines?store_id=abc", "invalid_request", nil, http.StatusBadRequest},
		{"/inventory/event-deadlines?store_id=2", "forbidden", access.ErrForbidden, http.StatusForbidden},
		{"/inventory/event-deadlines", "not_found", analytics.ErrNoOutlook, http.StatusNotFound},
	} {
		f := newFake()
		f.eventsErr = c.err
		got := send(f.server(), http.MethodGet, c.target, "")
		if _, called := f.stores["events"]; got.Code != c.status || !strings.Contains(got.Body.String(), `"code":"`+c.code+`"`) || called != (c.err != nil) {
			t.Errorf("%s: 得た %d %s（呼ばれた: %v）", c.target, got.Code, got.Body, called)
		}
	}
}

// T-657: チャットの答えにも、一覧と同じ形で入る。店長なら、絞った店舗も付く
func TestEventAnswersUseTheSameShapeAsTheList(t *testing.T) {
	f := newFake()
	f.store = &access.Store{ID: 3, Name: "新宿店"}
	f.answer = &chat.Reply{Outcome: chat.Answered, Message: "答え", Report: analytics.EventReport{AsOf: day("2026-11-30"), Rows: []analytics.EventRow{{
		EventName: "クリスマス", EventDate: day("2026-12-24"), StoreID: 3, StoreName: "新宿店", ProductID: 205, ProductName: "クリスマスケーキ",
		Delivery: day("2026-12-22"), OrderBy: day("2026-12-15"), DaysLeft: 15, Needed: 62.4, Shortfall: 63,
	}}}}
	got := send(f.server(), http.MethodPost, "/chat", `{"question":"クリスマスの発注はいつまで？"}`)
	var body struct {
		StoreScope struct {
			StoreID int `json:"store_id"`
		} `json:"store_scope"`
		Result struct {
			Kind string           `json:"kind"`
			Rows []map[string]any `json:"rows"`
		} `json:"result"`
	}
	if err := json.Unmarshal(got.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if got.Code != http.StatusOK || body.StoreScope.StoreID != 3 || body.Result.Kind != "event_deadlines" || len(body.Result.Rows) != 1 || body.Result.Rows[0]["order_by"] != "2026-12-15" {
		t.Errorf("得た: %d %s", got.Code, got.Body)
	}
}
