package http_test

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
)

// knownReport は、集計のページの部品が返す、既知の結果。2026-11 の新宿店だけ
func knownReport() analytics.MonthlyReport {
	sums := analytics.Sums{Sales: 900, Units: 5, Customers: 9, StockDays: 2, StockDaySum: 30}
	return analytics.MonthlyReport{
		Month:   time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC),
		Months:  []time.Time{time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)},
		Scope:   &analytics.StoreRef{ID: 1, Name: "新宿店"},
		Choices: []analytics.StoreRef{{ID: 1, Name: "新宿店"}},
		Total:   analytics.Figures{Sums: sums, LastYear: &analytics.Sums{Sales: 600, Customers: 6}},
		Stores:  []analytics.StoreFigures{{StoreID: 1, StoreName: "新宿店", Figures: analytics.Figures{Sums: sums}}},
	}
}

func decode(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("本文が JSON ではありません: %v %q", err, recorder.Body.String())
	}
	return body
}

// T-279
func TestMonthlyReportEntrance(t *testing.T) {
	f := newFake()
	f.monthly = knownReport()
	got := send(f.server(), http.MethodGet, "/reports/monthly?month=2026-11&store_id=1", "")
	if got.Code != http.StatusOK {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	if f.monthlyMonth == nil || f.monthlyMonth.Format("2006-01") != "2026-11" || f.monthlyStore == nil || *f.monthlyStore != 1 {
		t.Errorf("部品に渡った月と店舗: %v・%v", f.monthlyMonth, f.monthlyStore)
	}
	body := decode(t, got)
	if body["month"] != "2026-11" {
		t.Errorf("month: %v", body["month"])
	}
	total, _ := body["total"].(map[string]any)
	if total["sales"] != float64(900) || total["customers"] != float64(9) || total["sales_yoy"] != 1.5 {
		t.Errorf("total: %v", total)
	}
	// 客単価は 900 ÷ 9。割れない値（欠品率）は入らない
	if total["spend"] != float64(100) {
		t.Errorf("客単価: %v", total["spend"])
	}
	if _, found := total["stockout_rate"]; found {
		t.Errorf("割れない値は入らないはず: %v", total)
	}
	stores, _ := body["stores"].([]any)
	if len(stores) != 1 || stores[0].(map[string]any)["store_name"] != "新宿店" || stores[0].(map[string]any)["sales_share"] != float64(1) {
		t.Errorf("stores: %v", body["stores"])
	}
}

// T-279: 月と店舗を省くと、部品には「指定なし」が渡る
func TestMonthlyReportDefaults(t *testing.T) {
	f := newFake()
	f.monthly = knownReport()
	send(f.server(), http.MethodGet, "/reports/monthly", "")
	if f.monthlyMonth != nil || f.monthlyStore != nil {
		t.Errorf("部品に渡った月と店舗: %v・%v", f.monthlyMonth, f.monthlyStore)
	}
}

// T-279
func TestMonthlyReportFailures(t *testing.T) {
	cases := map[string]struct {
		fail   error
		status int
		code   string
	}{
		"担当でない店舗": {access.ErrForbidden, http.StatusForbidden, "forbidden"},
		"指定の誤り":   {analytics.ErrInvalidQuery, http.StatusBadRequest, "invalid_request"},
		"集計がまだない": {analytics.ErrNoAggregates, http.StatusNotFound, "not_found"},
	}
	for _, target := range []string{"/reports/monthly", "/reports/monthly/excel"} {
		for name, c := range cases {
			f := newFake()
			f.fail = c.fail
			got := send(f.server(), http.MethodGet, target, "")
			body := decode(t, got)
			if got.Code != c.status || body["code"] != c.code {
				t.Errorf("%s %s: 得た: %d %s", target, name, got.Code, got.Body)
			}
		}
	}
}

// T-279: トークンがなければ 401
func TestMonthlyReportNeedsLogin(t *testing.T) {
	for _, target := range []string{"/reports/monthly", "/reports/monthly/excel"} {
		f := newFake()
		recorder := httptest.NewRecorder()
		f.server().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, target, nil))
		if recorder.Code != http.StatusUnauthorized {
			t.Errorf("%s: 得た: %d %s", target, recorder.Code, recorder.Body)
		}
		if _, called := f.stores["monthly"]; called {
			t.Errorf("%s: 部品を呼んでいます", target)
		}
	}
}

// T-281
func TestMonthlyExcelEntrance(t *testing.T) {
	f := newFake()
	f.monthly = knownReport()
	got := send(f.server(), http.MethodGet, "/reports/monthly/excel?month=2026-11", "")
	if got.Code != http.StatusOK {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	if contentType := got.Header().Get("Content-Type"); contentType != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		t.Errorf("Content-Type: %q", contentType)
	}
	disposition := got.Header().Get("Content-Disposition")
	if !strings.HasPrefix(disposition, "attachment;") || !strings.Contains(disposition, "storechat-monthly-2026-11-1.xlsx") {
		t.Errorf("Content-Disposition: %q", disposition)
	}
	// xlsx は zip。中に、シートの定義がある
	archive, err := zip.NewReader(bytes.NewReader(got.Body.Bytes()), int64(got.Body.Len()))
	if err != nil {
		t.Fatalf("xlsx（zip）として読めません: %v", err)
	}
	found := false
	for _, file := range archive.File {
		found = found || file.Name == "xl/workbook.xml"
	}
	if !found {
		t.Errorf("xl/workbook.xml がありません")
	}
}
