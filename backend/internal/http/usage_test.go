package http_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"storechat/internal/access"
	httpapi "storechat/internal/http"
	"storechat/internal/http/api"
	"storechat/internal/usage"
)

// T-390: 店長が、本部だけの操作を呼ぶと 403 で、入口の処理は呼ばれない。本部は通る（docs/adr/0051-role-pages.md）。
// 役割を書いていない操作を店長が通ることは、TestEveryEntrancePassesTheCallerOn が確かめる
func TestManagersCannotCallHeadOfficeOperations(t *testing.T) {
	manager := newFake()
	manager.store = &access.Store{ID: 3, Name: "新宿店"}
	got := send(manager.server(), http.MethodGet, "/usage/daily", "")
	if got.Code != http.StatusForbidden ||
		strings.TrimSpace(got.Body.String()) != `{"code":"forbidden","message":"この機能は、本部だけが使えます。"}` {
		t.Errorf("店長: 得た: %d %s", got.Code, got.Body)
	}
	if _, called := manager.stores["usage"]; called {
		t.Error("店長: 断ったのに、入口の処理が呼ばれています")
	}

	hq := newFake()
	got = send(hq.server(), http.MethodGet, "/usage/daily", "")
	if _, called := hq.stores["usage"]; got.Code != http.StatusOK || !called {
		t.Errorf("本部: 得た: %d %s（呼ばれた: %v）", got.Code, got.Body, called)
	}
}

// T-390: 本部だけの操作は、利用の合計と、調べる答え（docs/adr/0072-bigquery-fallback.md）と、その採用（docs/adr/0075-adopted-queries.md）だけ。足すとき・外すときは、ここも直す
func TestOnlyTheUsageTotalsAreForHeadOfficeOnly(t *testing.T) {
	spec, err := api.GetSwagger()
	if err != nil {
		t.Fatal(err)
	}
	got, err := httpapi.RolesOf(spec)
	if err != nil {
		t.Fatal(err)
	}
	want := httpapi.Roles{"GET /usage/daily": {access.RoleHQ}, "POST /chat/explore": {access.RoleHQ},
		"GET /explorations": {access.RoleHQ}, "PUT /explorations/:answer_id/review": {access.RoleHQ}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("得た: %v\n期待: %v", got, want)
	}
}

// T-391: GET /usage/daily は、今日の値と上限、日ごとの行を返す。日は、日本時間の日付
func TestUsageTotalsAreReturnedAsTheSpecSays(t *testing.T) {
	japan := time.FixedZone("JST", 9*60*60)
	f := newFake()
	f.totals = usage.Totals{
		Today: usage.Today{CostYen: 1.5, CostLimitYen: 300, GuideAnswers: 2, GuideLimit: 500},
		Days: []usage.Day{
			{Date: time.Date(2026, 12, 21, 0, 0, 0, 0, japan)},
			{Date: time.Date(2026, 12, 22, 0, 0, 0, 0, japan), Users: 3, Answered: 2, Clarified: 2, Refused: 4, Failed: 1, GuideAnswers: 2, CostYen: 6},
		},
	}
	got := send(f.server(), http.MethodGet, "/usage/daily", "")
	if got.Code != http.StatusOK {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	const want = `{
		"today": {"cost_yen": 1.5, "cost_limit_yen": 300, "guide_answers": 2, "guide_limit": 500},
		"days": [
			{"day": "2026-12-21", "users": 0, "answered": 0, "clarified": 0, "refused": 0, "failed": 0, "guide_answers": 0, "cost_yen": 0},
			{"day": "2026-12-22", "users": 3, "answered": 2, "clarified": 2, "refused": 4, "failed": 1, "guide_answers": 2, "cost_yen": 6}
		]
	}`
	var gotJSON, wantJSON any
	if err := json.Unmarshal(got.Body.Bytes(), &gotJSON); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &wantJSON); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotJSON, wantJSON) {
		t.Errorf("得た: %s\n期待: %s", got.Body, want)
	}
}
