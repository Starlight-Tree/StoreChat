package warehouse_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"

	"storechat/internal/warehouse"
)

// fakeRegister は、レジの代わり。表 × 月ごとに、返すファイルと件数・合計を決める。
type fakeRegister struct {
	first, last string
	content     map[string]string // 「表 月」（一覧の表は「表」）
	manifests   map[string]warehouse.Manifest
	fail        string // この仕事は失敗する

	mu    sync.Mutex
	asked []string
}

var errRegister = errors.New("レジに届きません")

func (f *fakeRegister) Period(context.Context) (warehouse.Month, warehouse.Month, error) {
	first, err := warehouse.ParseMonth(f.first)
	if err != nil {
		return warehouse.Month{}, warehouse.Month{}, err
	}
	last, err := warehouse.ParseMonth(f.last)
	return first, last, err
}

func (f *fakeRegister) Export(_ context.Context, table warehouse.Table, month warehouse.Month) ([]byte, warehouse.Manifest, error) {
	key := table.Name
	if !table.Whole {
		key += " " + month.String()
	}
	f.mu.Lock()
	f.asked = append(f.asked, key)
	f.mu.Unlock()
	if key == f.fail {
		return nil, warehouse.Manifest{}, errRegister
	}
	return []byte(f.content[key]), f.manifests[key], nil
}

// memoryLanding は、置き場の代わり。置いた順と中身を覚える。
type memoryLanding struct {
	mu    sync.Mutex
	names []string
	files map[string]string
}

func (m *memoryLanding) Put(_ context.Context, name string, content []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.files == nil {
		m.files = map[string]string{}
	}
	m.names = append(m.names, name)
	m.files[name] = string(content)
	return nil
}

func salesRegister() *fakeRegister {
	return &fakeRegister{
		content: map[string]string{
			"sales_daily 2026-09": "day_date,store_id,product_id,units,price,sales_amount,on_promotion\n2026-09-01,1,101,10,200,2000,false\n2026-09-30,1,102,4,150,600,false\n",
			"stores":              "store_id,store_name,region_id,location_type\n1,\"新宿,東口\",1,station\n",
		},
		manifests: map[string]warehouse.Manifest{
			"sales_daily 2026-09": {Rows: 2, Sums: map[string]int64{"units": 14, "sales_amount": 2600}},
			"stores":              {Rows: 1},
		},
	}
}

// T-345: 受け取ったファイルの件数か合計が、API が返した数と違うときは、置き場に置かず、表と月を付けたエラーを返す
func TestReceiveRefusesAFileThatDiffersFromTheRegister(t *testing.T) {
	for name, manifest := range map[string]warehouse.Manifest{
		"件数":    {Rows: 3, Sums: map[string]int64{"units": 14, "sales_amount": 2600}},
		"合計":    {Rows: 2, Sums: map[string]int64{"units": 15, "sales_amount": 2600}},
		"合計の欠け": {Rows: 2, Sums: map[string]int64{"units": 14}},
	} {
		register := salesRegister()
		register.manifests["sales_daily 2026-09"] = manifest
		landing := &memoryLanding{}

		err := warehouse.ReceiveAll(context.Background(), register, landing, checkTasks(t)[:1], 4)

		if err == nil || !strings.Contains(err.Error(), "sales_daily 2026-09") {
			t.Errorf("%s: %v", name, err)
		}
		if len(landing.names) != 0 {
			t.Errorf("%s: 置き場に置きました: %v", name, landing.names)
		}
	}
}

// T-347: 同じ月を受け取り直すと、置き場の同じ名前のファイルと送り状を上書きし、ファイルは増えない
func TestReceiveOverwritesTheSameNames(t *testing.T) {
	landing := &memoryLanding{}
	register := salesRegister()
	for range 2 {
		if err := warehouse.ReceiveAll(context.Background(), register, landing, checkTasks(t), 1); err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"pos/sales_daily/2026-09.csv", "pos/sales_daily/2026-09.manifest.json", "pos/stores/all.csv", "pos/stores/all.manifest.json"}
	if len(landing.files) != len(want) || len(landing.names) != 2*len(want) {
		t.Errorf("ファイル %d、置いた回数 %d", len(landing.files), len(landing.names))
	}
	if !slices.Equal(landing.names[:len(want)], want) {
		t.Errorf("置いた順: %v（データのファイルの後に送り状）", landing.names[:len(want)])
	}
	if got := landing.files["pos/sales_daily/2026-09.manifest.json"]; got != `{"rows":2,"sums":{"sales_amount":2600,"units":14}}`+"\n" {
		t.Errorf("送り状: %q", got)
	}
	if got := landing.files["pos/stores/all.csv"]; got != register.content["stores"] {
		t.Errorf("中身: %q", got)
	}
}

// T-348: 受け取る仕事は、レジのデータがある最初の月から最後の月まで。「最後の月だけ」では最後の月だけ。一覧の表は 1 つずつ。
// 1 つ失敗したら残りを始めない
func TestPlanReceiveCoversTheRegisterTables(t *testing.T) {
	register := &fakeRegister{first: "2026-08", last: "2026-09"}
	for _, c := range []struct {
		latestOnly bool
		want       string
	}{
		{false, "sales_daily 2026-08, sales_daily 2026-09, store_daily 2026-08, store_daily 2026-09, hourly_sales 2026-08, hourly_sales 2026-09, stores 0001-01, products 0001-01, categories 0001-01, regions 0001-01"},
		{true, "sales_daily 2026-09, store_daily 2026-09, hourly_sales 2026-09, stores 0001-01, products 0001-01, categories 0001-01, regions 0001-01"},
	} {
		tasks, err := warehouse.PlanReceive(context.Background(), register, c.latestOnly)
		if err != nil {
			t.Fatal(err)
		}
		if got := describe(tasks); got != c.want {
			t.Errorf("最後の月だけ %v:\n%s\n期待:\n%s", c.latestOnly, got, c.want)
		}
	}

	failing := salesRegister()
	failing.fail = "sales_daily 2026-09"
	err := warehouse.ReceiveAll(context.Background(), failing, &memoryLanding{}, checkTasks(t), 1)
	if !errors.Is(err, errRegister) || !strings.Contains(err.Error(), "sales_daily 2026-09") {
		t.Errorf("エラー: %v", err)
	}
	if len(failing.asked) != 1 {
		t.Errorf("失敗の後にも受け取りました: %v", failing.asked)
	}
}
