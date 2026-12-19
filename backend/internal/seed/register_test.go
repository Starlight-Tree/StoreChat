package seed_test

import (
	"compress/gzip"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"storechat/internal/seed"
)

// registerServer は、模擬のレジを、短い期間のデータで立てる。
type registerServer struct {
	t        *testing.T
	register *seed.Register
	server   *httptest.Server

	mu  sync.Mutex
	now time.Time
}

func newRegisterServer(t *testing.T, build func(table string) error) *registerServer {
	t.Helper()
	s := &registerServer{t: t, register: seed.NewRegister(short()), now: time.Date(2026, time.December, 20, 0, 0, 0, 0, time.UTC)}
	s.register.Now = func() time.Time {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.now
	}
	s.register.Build = build
	s.server = httptest.NewServer(s.register.Handler())
	t.Cleanup(s.server.Close)
	return s
}

func (s *registerServer) advance(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = s.now.Add(d)
}

type exportState struct {
	Status string           `json:"status"`
	Rows   int64            `json:"rows"`
	Sums   map[string]int64 `json:"sums"`
	URL    string           `json:"url"`
}

func (s *registerServer) get(path string) (int, []byte) {
	s.t.Helper()
	response, err := http.Get(s.server.URL + path)
	if err != nil {
		s.t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		s.t.Fatal(err)
	}
	return response.StatusCode, body
}

// create は、作成を依頼し、状態コードと番号を返す。
func (s *registerServer) create(body string) (int, string) {
	s.t.Helper()
	response, err := http.Post(s.server.URL+"/exports", "application/json", strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	defer response.Body.Close()
	var created struct {
		ID string `json:"id"`
	}
	_ = json.NewDecoder(response.Body).Decode(&created)
	return response.StatusCode, created.ID
}

func (s *registerServer) state(id string) exportState {
	s.t.Helper()
	status, body := s.get("/exports/" + id)
	if status != http.StatusOK {
		s.t.Fatalf("状態の確認: %d %s", status, body)
	}
	var state exportState
	if err := json.Unmarshal(body, &state); err != nil {
		s.t.Fatal(err)
	}
	return state
}

// finished は、作成中でなくなるまで聞く。
func (s *registerServer) finished(id string) exportState {
	s.t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		state := s.state(id)
		if state.Status != "processing" {
			return state
		}
		if time.Now().After(deadline) {
			s.t.Fatal("作成が終わりません")
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// T-339: 表と期間を受けて作成を受け付ける。31 日を超える・終わりが前・知らない表・月ごとの表に期間がないときは 400
func TestRegisterAcceptsOnlyValidExports(t *testing.T) {
	s := newRegisterServer(t, nil)
	status, id := s.create(`{"table":"sales_daily","from":"2024-01-01","to":"2024-01-31"}`)
	if status != http.StatusAccepted || id == "" {
		t.Errorf("受け付け: %d %q", status, id)
	}
	if status, _ := s.create(`{"table":"stores"}`); status != http.StatusAccepted {
		t.Errorf("一覧の表: %d", status)
	}
	for name, body := range map[string]string{
		"32 日":         `{"table":"sales_daily","from":"2024-01-01","to":"2024-02-01"}`,
		"終わりが前":        `{"table":"sales_daily","from":"2024-01-31","to":"2024-01-01"}`,
		"知らない表":        `{"table":"payments","from":"2024-01-01","to":"2024-01-31"}`,
		"レジの表でない":      `{"table":"inventory_daily","from":"2024-01-01","to":"2024-01-31"}`,
		"期間がない":        `{"table":"sales_daily"}`,
		"日付の形が違う":      `{"table":"sales_daily","from":"2024/01/01","to":"2024-01-31"}`,
		"本文が JSON でない": `table=sales_daily`,
	} {
		if status, _ := s.create(body); status != http.StatusBadRequest {
			t.Errorf("%s: %d（期待は 400）", name, status)
		}
	}
}

// T-340: 作成は非同期で、出来るまでは「作成中」。出来たら件数・合計と URL。失敗したら「失敗」で URL は無い。知らない番号は 404
func TestRegisterReportsTheStateOfAnExport(t *testing.T) {
	release := make(chan struct{})
	s := newRegisterServer(t, func(table string) error {
		if table == "store_daily" {
			return errors.New("作れません")
		}
		<-release
		return nil
	})
	_, id := s.create(`{"table":"store_daily","from":"2024-01-01","to":"2024-01-31"}`)
	if state := s.finished(id); state.Status != "failed" || state.URL != "" {
		t.Errorf("失敗: %+v", state)
	}

	_, id = s.create(`{"table":"sales_daily","from":"2023-12-30","to":"2023-12-31"}`)
	if state := s.state(id); state.Status != "processing" || state.URL != "" {
		t.Errorf("作成中: %+v", state)
	}
	close(release)
	state := s.finished(id)
	var units, amount int64
	var rows int64
	for _, r := range short().Sales {
		if r.Date.Year() == 2023 {
			rows++
			units += int64(r.Units)
			amount += int64(r.Amount)
		}
	}
	if state.Status != "done" || state.URL == "" || state.Rows != rows || !maps.Equal(state.Sums, map[string]int64{"units": units, "sales_amount": amount}) {
		t.Errorf("出来た: %+v（期待は %d 件、%d、%d）", state, rows, units, amount)
	}
	if status, _ := s.get("/exports/unknown"); status != http.StatusNotFound {
		t.Errorf("知らない番号: %d", status)
	}
}

// T-341: ダウンロードした CSV（gzip）は、その期間の行だけで、見出しと列の順は置き場のファイルと同じ。一覧の表は全部の行
func TestRegisterDownloadsTheRowsOfThePeriod(t *testing.T) {
	s := newRegisterServer(t, nil)
	download := func(body string) [][]string {
		_, id := s.create(body)
		status, content := s.get(s.finished(id).URL)
		if status != http.StatusOK {
			t.Fatalf("ダウンロード: %d", status)
		}
		reader, err := gzip.NewReader(strings.NewReader(string(content)))
		if err != nil {
			t.Fatal(err)
		}
		records, err := csv.NewReader(reader).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		return records
	}

	records := download(`{"table":"sales_daily","from":"2024-01-01","to":"2024-01-31"}`)
	if got := strings.Join(records[0], ","); got != "day_date,store_id,product_id,units,price,sales_amount,on_promotion" {
		t.Errorf("見出し: %s", got)
	}
	if want := 31 * len(short().Stores) * len(short().Products); len(records)-1 != want {
		t.Errorf("行数: %d（期待は %d）", len(records)-1, want)
	}
	for _, row := range records[1:] {
		if !strings.HasPrefix(row[0], "2024-01-") {
			t.Fatalf("期間の外の行: %s", row[0])
		}
	}
	stores := download(`{"table":"stores"}`)
	if len(stores)-1 != len(short().Stores) || stores[1][0] != strconv.Itoa(short().Stores[0].ID) {
		t.Errorf("店舗の一覧: %d 行", len(stores)-1)
	}
}

// T-342: ダウンロードの URL は、1 時間で使えなくなる。直前は使え、過ぎると 410
func TestRegisterDownloadLinkExpiresAfterAnHour(t *testing.T) {
	s := newRegisterServer(t, nil)
	_, id := s.create(`{"table":"stores"}`)
	url := s.finished(id).URL

	s.advance(time.Hour - time.Second)
	if status, _ := s.get(url); status != http.StatusOK {
		t.Errorf("直前: %d", status)
	}
	s.advance(2 * time.Second)
	if status, _ := s.get(url); status != http.StatusGone {
		t.Errorf("過ぎた後: %d（期待は 410）", status)
	}
}

// T-350: インスタンスが入れ替わっても、作成の番号は前の番号と重ならない。入れ替わる前の番号は 404
func TestRegisterDoesNotReuseExportIDsAfterARestart(t *testing.T) {
	_, before := newRegisterServer(t, nil).create(`{"table":"stores"}`)
	restarted := newRegisterServer(t, nil)
	_, after := restarted.create(`{"table":"stores"}`)
	if before == after {
		t.Errorf("同じ番号: %q", after)
	}
	if status, _ := restarted.get("/exports/" + before); status != http.StatusNotFound {
		t.Errorf("入れ替わる前の番号: %d（期待は 404）", status)
	}
}

// T-343: データがある最初の日と最後の日を返す
func TestRegisterReportsTheDaysItHas(t *testing.T) {
	status, body := newRegisterServer(t, nil).get("/period")
	if status != http.StatusOK || strings.TrimSpace(string(body)) != `{"first_day":"2023-12-30","last_day":"2024-02-02"}` {
		t.Errorf("期間: %d %s", status, body)
	}
}
