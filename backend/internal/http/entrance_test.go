package http_test

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"storechat/internal/access"
	"storechat/internal/auth"
)

// どの入口にも、通る要求を 1 つずつ。call は、入口が呼ぶ部品の操作の名前
var operations = []struct{ call, method, target, body string }{
	{"sales", http.MethodGet, "/sales?group_by=month", ""},
	{"ranking", http.MethodGet, "/sales/ranking", ""},
	{"inventory", http.MethodGet, "/inventory", ""},
	{"stockouts", http.MethodGet, "/inventory/stockouts", ""},
	{"spend", http.MethodGet, "/customers/spend", ""},
	{"repeat", http.MethodGet, "/customers/repeat", ""},
	{"monthly", http.MethodGet, "/reports/monthly", ""},
	{"monthly", http.MethodGet, "/reports/monthly/excel", ""},
	{"forecast", http.MethodGet, "/forecasts?product_id=1", ""},
	{"accuracy", http.MethodGet, "/forecasts/accuracy", ""},
	{"catalog", http.MethodGet, "/catalog", ""},
	{"chat", http.MethodPost, "/chat", `{"question":"月別の売上を見せて"}`},
	{"guide", http.MethodPost, "/guide", `{"topic":"sales"}`},
	{"conversations", http.MethodGet, "/conversations", ""},
	{"conversation", http.MethodGet, "/conversations/2f0f9a0e-3b0a-4a53-9a9d-2b9a2f0f9a0e", ""},
	{"delete conversation", http.MethodDelete, "/conversations/2f0f9a0e-3b0a-4a53-9a9d-2b9a2f0f9a0e", ""},
	{"display name", http.MethodPut, "/me/display-name", `{"display_name":"山田 太郎"}`},
	{"paper", http.MethodPost, "/reports/a3", `{"conversation_id":"2f0f9a0e-3b0a-4a53-9a9d-2b9a2f0f9a0e","answer":1}`},
}

// D-11: 店長の要求は、どの入口でも、担当の店舗の制限と利用者の番号が、部品の呼び出しまで届く（docs/adr/0014-roles.md）
func TestEveryEntrancePassesTheCallerOn(t *testing.T) {
	for _, op := range operations {
		f := newFake()
		f.store = &access.Store{ID: 3, Name: "新宿店"}
		got := send(f.server(), op.method, op.target, op.body)

		store, called := f.stores[op.call]
		if !called {
			t.Errorf("%s: 部品が呼ばれていません: %d %s", op.call, got.Code, got.Body)
			continue
		}
		if store == nil || *store != 3 {
			t.Errorf("%s: 担当の店舗の制限が届いていません: %v", op.call, store)
		}
		if user, asked := f.users[op.call]; asked && user != userID {
			t.Errorf("%s: 利用者の番号が違います: %d", op.call, user)
		}
	}
}

// 想定外の失敗は、決まった 500 だけを返し、理由は返さない
func TestEveryEntranceHidesUnexpectedFailures(t *testing.T) {
	for _, op := range operations {
		f := newFake()
		f.fail = errors.New("DB に届かない")
		got := send(f.server(), op.method, op.target, op.body)
		if got.Code != http.StatusInternalServerError ||
			strings.TrimSpace(got.Body.String()) != `{"code":"internal","message":"エラーが起きました。"}` {
			t.Errorf("%s: 得た: %d %s", op.call, got.Code, got.Body)
		}
	}
}

// 読めない本文・大きすぎる本文・仕様に合わない指定は、決まった 400 を返し、部品を呼ばない
func TestEntrancesRejectBadRequests(t *testing.T) {
	huge := fmt.Sprintf(`{"question":"a","padding":%q}`, strings.Repeat("a", 16<<10))
	const invalid = `{"code":"invalid_request","message":"送った内容に誤りがあります。"}`
	cases := map[string]struct{ method, target, body string }{
		"壊れた JSON（chat）":     {http.MethodPost, "/chat", `{"question":`},
		"壊れた JSON（guide）":    {http.MethodPost, "/guide", `{`},
		"壊れた JSON（login）":    {http.MethodPost, "/login", `[`},
		"本文がない（chat）":        {http.MethodPost, "/chat", ""},
		"本文がない（login）":       {http.MethodPost, "/login", ""},
		"16 KiB を超える（chat）":  {http.MethodPost, "/chat", huge},
		"16 KiB を超える（guide）": {http.MethodPost, "/guide", `{"topic":"sales",` + huge[1:]},
		"16 KiB を超える（login）": {http.MethodPost, "/login", `{"id_token":"a",` + huge[1:]},
		"必須の指定がない":           {http.MethodGet, "/sales", ""},
		"指定の型が違う":            {http.MethodGet, "/forecasts?product_id=abc", ""},
		"会話の番号の形が違う":         {http.MethodGet, "/conversations/abc", ""},
		"月の形が違う":             {http.MethodGet, "/inventory?month=11", ""},
		"集計の月の形が違う":          {http.MethodGet, "/reports/monthly?month=11", ""},
		"集計の店舗の型が違う":         {http.MethodGet, "/reports/monthly?store_id=abc", ""},
		"Excel の月の形が違う":      {http.MethodGet, "/reports/monthly/excel?month=11", ""},
	}
	for name, c := range cases {
		f := newFake()
		got := send(f.server(), c.method, c.target, c.body)
		if got.Code != http.StatusBadRequest || strings.TrimSpace(got.Body.String()) != invalid {
			t.Errorf("%s: 得た: %d %s", name, got.Code, got.Body)
		}
		if len(f.stores) != 0 {
			t.Errorf("%s: 部品を呼んでいます: %v", name, f.stores)
		}
	}
}

// T-526: 入り方が users の記録（Google）と違うセッション Cookie は、どの入口でも 401 で、部品を呼ばない
func TestEveryEntranceRejectsAnotherSignIn(t *testing.T) {
	for _, op := range operations {
		f := newFake()
		f.cookie.SignIn = auth.SignInPassword
		got := send(f.server(), op.method, op.target, op.body)
		if got.Code != http.StatusUnauthorized || len(f.stores) != 0 {
			t.Errorf("%s: 得た: %d %s（呼んだ部品 %v）", op.call, got.Code, got.Body, f.stores)
		}
	}
}
