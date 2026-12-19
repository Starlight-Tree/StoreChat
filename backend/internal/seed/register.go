package seed

// 模擬のレジ（docs/adr/0046-source-systems.md）。借りる形のレジの CSV の API の流れ
// （依頼 → 非同期で作成 → 期限つきのダウンロードの URL）だけを真似る。認証や項目は真似ない。

import (
	"bytes"
	"compress/gzip"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"storechat/internal/warehouse"
)

const (
	maxExportDays = 31        // 1 回の依頼の期間
	downloadLife  = time.Hour // ダウンロードの URL が使える長さ
)

// Register は、生成したデータを持つ、模擬のレジ。作った CSV はメモリに持つ（1 台で動かす）。
type Register struct {
	data *Dataset
	// Now は、今の時刻（期限に使う）。
	Now func() time.Time
	// Build は、作成の前に呼ぶ。失敗を返すと、その作成は「失敗」になる（テストで差し替える。nil なら何もしない）。
	Build func(table string) error

	mu      sync.Mutex
	exports map[string]*export
}

type export struct {
	status   string // processing・done・failed
	manifest warehouse.Manifest
	content  []byte // gzip の CSV
	expires  time.Time
}

// NewRegister は、data を持つレジ。
func NewRegister(data *Dataset) *Register {
	return &Register{data: data, Now: time.Now, exports: map[string]*export{}}
}

// Handler は、レジの HTTP の入口。
func (r *Register) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /exports", r.create)
	mux.HandleFunc("GET /exports/{id}", r.state)
	mux.HandleFunc("GET /downloads/{id}", r.download)
	mux.HandleFunc("GET /period", r.period)
	return mux
}

// exportRequest は、作成の依頼。一覧の表は、期間を省く。
type exportRequest struct {
	Table string `json:"table"`
	From  string `json:"from"`
	To    string `json:"to"`
}

func (r *Register) create(w http.ResponseWriter, request *http.Request) {
	var asked exportRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, request.Body, 4<<10)).Decode(&asked); err != nil {
		http.Error(w, "依頼を読めません", http.StatusBadRequest)
		return
	}
	table, rows, err := r.rows(asked)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	r.mu.Lock()
	// 連番にしない。インスタンスが入れ替わると 1 から振り直され、前の番号が別の依頼を指す
	id := uuid.NewString()
	job := &export{status: "processing"}
	r.exports[id] = job
	r.mu.Unlock()

	go r.build(job, table, rows)
	writeJSON(w, http.StatusAccepted, map[string]string{"id": id})
}

// rows は、依頼を確かめて、表と、出す行の番号を返す。
func (r *Register) rows(asked exportRequest) (sourceTable, []int, error) {
	meta, err := warehouse.ParseTable(asked.Table)
	if err != nil || meta.System != warehouse.SystemPOS {
		return sourceTable{}, nil, fmt.Errorf("レジの表ではありません: %q", asked.Table)
	}
	var from, to time.Time
	if !meta.Whole {
		from, err = time.Parse(time.DateOnly, asked.From)
		if err == nil {
			to, err = time.Parse(time.DateOnly, asked.To)
		}
		switch {
		case err != nil:
			return sourceTable{}, nil, fmt.Errorf("期間を「2026-09-01」の形で指定してください")
		case to.Before(from):
			return sourceTable{}, nil, fmt.Errorf("期間の終わりが、始まりより前です")
		case to.Sub(from) >= maxExportDays*24*time.Hour:
			return sourceTable{}, nil, fmt.Errorf("期間は %d 日以内にしてください", maxExportDays)
		}
	}
	for _, table := range sourceTables(r.data) {
		if table.name != meta.Name {
			continue
		}
		var rows []int
		for i := range table.count {
			if meta.Whole || (!table.day(i).Before(from) && !table.day(i).After(to)) {
				rows = append(rows, i)
			}
		}
		return table, rows, nil
	}
	return sourceTable{}, nil, fmt.Errorf("レジの表ではありません: %q", asked.Table)
}

// build は、CSV（gzip）と、件数・合計を作る。
func (r *Register) build(job *export, table sourceTable, rows []int) {
	content, manifest, err := r.compress(table, rows)
	r.mu.Lock()
	defer r.mu.Unlock()
	if err != nil {
		job.status = "failed"
		return
	}
	job.status, job.content, job.manifest = "done", content, manifest
	job.expires = r.Now().Add(downloadLife)
}

func (r *Register) compress(table sourceTable, rows []int) ([]byte, warehouse.Manifest, error) {
	manifest := warehouse.Manifest{Rows: int64(len(rows))}
	if r.Build != nil {
		if err := r.Build(table.name); err != nil {
			return nil, manifest, err
		}
	}
	meta, err := warehouse.ParseTable(table.name)
	if err != nil {
		return nil, manifest, err
	}
	var content bytes.Buffer
	zipped := gzip.NewWriter(&content)
	out := csv.NewWriter(zipped)
	if err := out.Write(table.columns); err != nil {
		return nil, manifest, err
	}
	for _, i := range rows {
		row := table.row(i)
		if err := out.Write(row); err != nil {
			return nil, manifest, err
		}
		if err := addSums(&manifest, meta.Sums(), table.columns, row); err != nil {
			return nil, manifest, err
		}
	}
	out.Flush()
	if err := out.Error(); err != nil {
		return nil, manifest, err
	}
	if err := zipped.Close(); err != nil {
		return nil, manifest, err
	}
	return content.Bytes(), manifest, nil
}

// find は、番号の作成を、今の状態の写しで返す。
func (r *Register) find(id string) (export, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	job, ok := r.exports[id]
	if !ok {
		return export{}, false
	}
	return *job, true
}

func (r *Register) state(w http.ResponseWriter, request *http.Request) {
	id := request.PathValue("id")
	job, ok := r.find(id)
	if !ok {
		http.NotFound(w, request)
		return
	}
	answer := struct {
		Status string           `json:"status"`
		Rows   int64            `json:"rows,omitempty"`
		Sums   map[string]int64 `json:"sums,omitempty"`
		URL    string           `json:"url,omitempty"`
	}{Status: job.status}
	if job.status == "done" {
		answer.Rows, answer.Sums, answer.URL = job.manifest.Rows, job.manifest.Sums, "/downloads/"+id
	}
	writeJSON(w, http.StatusOK, answer)
}

func (r *Register) download(w http.ResponseWriter, request *http.Request) {
	job, ok := r.find(request.PathValue("id"))
	switch {
	case !ok || job.status != "done":
		http.NotFound(w, request)
	case !r.Now().Before(job.expires):
		http.Error(w, "URL の期限が切れています", http.StatusGone)
	default:
		w.Header().Set("Content-Type", "application/gzip")
		_, _ = w.Write(job.content)
	}
}

func (r *Register) period(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, struct {
		FirstDay string `json:"first_day"`
		LastDay  string `json:"last_day"`
	}{r.data.Days[0].Date.Format(time.DateOnly), r.data.Days[len(r.data.Days)-1].Date.Format(time.DateOnly)})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
