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
	// T-524: 前の年の値は、前年比と同じ範囲（LastYear）から出す。客単価は 600 ÷ 6
	if total["sales_last_year"] != float64(600) || total["customers_last_year"] != float64(6) || total["spend_last_year"] != float64(100) {
		t.Errorf("前の年の値: %v", total)
	}
	// 客単価は 900 ÷ 9。割れない値（欠品率）は入らない
	if total["spend"] != float64(100) {
		t.Errorf("客単価: %v", total["spend"])
	}
	if _, found := total["stockout_rate"]; found {
		t.Errorf("割れない値は入らないはず: %v", total)
	}
	stores, _ := body["stores"].([]any)
	// T-524: 前の年のデータがなければ、入らない
	for _, name := range []string{"sales_last_year", "customers_last_year", "spend_last_year"} {
		if _, found := stores[0].(map[string]any)["figures"].(map[string]any)[name]; found {
			t.Errorf("%s は入らないはず: %v", name, stores[0])
		}
	}
	if len(stores) != 1 || stores[0].(map[string]any)["store_name"] != "新宿店" || stores[0].(map[string]any)["sales_share"] != float64(1) {
		t.Errorf("stores: %v", body["stores"])
	}
}

// T-294
func TestMonthlyReportHasTrendMetricsAndRegions(t *testing.T) {
	f := newFake()
	report := knownReport()
	report.Scope = nil
	salesBefore, customersBefore := int64(600), int64(6)
	report.Trend = []analytics.TrendPoint{
		{Month: report.Month.AddDate(0, -1, 0), Sales: 500},
		{Month: report.Month, Sales: 900, Customers: 9, SalesLastYear: &salesBefore, CustomersLastYear: &customersBefore},
	}
	report.Total = analytics.Figures{Sums: analytics.Sums{Sales: 1200, Customers: 12}}
	report.Regions = []analytics.RegionFigures{
		{RegionID: 1, RegionName: "関東", Figures: analytics.Figures{
			Sums: analytics.Sums{Sales: 900, Customers: 9}, LastYear: &analytics.Sums{Sales: 600, Customers: 6}}},
		{RegionID: 2, RegionName: "関西", Figures: analytics.Figures{Sums: analytics.Sums{Sales: 300, Customers: 3}}},
	}
	f.monthly = report
	got := send(f.server(), http.MethodGet, "/reports/monthly", "")
	if got.Code != http.StatusOK {
		t.Fatalf("得た: %d %s", got.Code, got.Body)
	}
	body := decode(t, got)

	trend, _ := body["trend"].([]any)
	if len(trend) != 2 {
		t.Fatalf("trend: %v", body["trend"])
	}
	empty, last := trend[0].(map[string]any), trend[1].(map[string]any)
	// 2026-11 は、客数 9 人・客単価 100 円。前の年は、6 人・100 円
	if last["customers"] != float64(9) || last["customers_last_year"] != float64(6) || last["spend"] != float64(100) || last["spend_last_year"] != float64(100) {
		t.Errorf("2026-11 の月別: %v", last)
	}
	// 客数が 0 の月は、客単価が入らない。前の年のデータがない月は、前の年の値が入らない
	if empty["customers"] != float64(0) {
		t.Errorf("客数のない月: %v", empty)
	}
	for _, name := range []string{"spend", "customers_last_year", "spend_last_year"} {
		if _, found := empty[name]; found {
			t.Errorf("%s は入らないはず: %v", name, empty)
		}
	}

	regions, _ := body["regions"].([]any)
	if len(regions) != 2 {
		t.Fatalf("regions: %v", body["regions"])
	}
	kanto, kansai := regions[0].(map[string]any), regions[1].(map[string]any)
	figures, _ := kanto["figures"].(map[string]any)
	if kanto["region_id"] != float64(1) || kanto["region_name"] != "関東" || kanto["sales_share"] != 0.75 ||
		figures["sales"] != float64(900) || figures["sales_yoy"] != 1.5 || figures["spend"] != float64(100) {
		t.Errorf("関東: %v", kanto)
	}
	figures, _ = kansai["figures"].(map[string]any)
	if kansai["region_name"] != "関西" || kansai["sales_share"] != 0.25 || figures["sales"] != float64(300) {
		t.Errorf("関西: %v", kansai)
	}
	if _, found := figures["sales_yoy"]; found {
		t.Errorf("前の年がない地域の前年比は、入らないはず: %v", figures)
	}

	// 地域の小計がないとき（店舗を選んだとき・店長）は、空の並び
	f = newFake()
	f.monthly = knownReport()
	body = decode(t, send(f.server(), http.MethodGet, "/reports/monthly?store_id=1", ""))
	if none, ok := body["regions"].([]any); !ok || len(none) != 0 {
		t.Errorf("regions は、空の並びのはず: %v", body["regions"])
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
