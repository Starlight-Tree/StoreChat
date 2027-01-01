package warehouse_test

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"

	"storechat/internal/warehouse"
)

// fakeDelivery は、配る元（BigQuery）と配る先（アプリの DB）の偽物。書いた順と、同時に書いた数を覚える。
type fakeDelivery struct {
	rows      int64 // 1 回の読み書きの行数
	readFail  string
	writeFail string

	mu         sync.Mutex
	written    []string
	writing    int
	maxWriting int
}

var errDelivery = errors.New("届きません")

func (f *fakeDelivery) read(label string, w io.Writer) (int64, error) {
	if label == f.readFail {
		return 0, errDelivery
	}
	_, err := io.WriteString(w, label)
	return f.rows, err
}

func (f *fakeDelivery) write(label string, csv io.Reader) (int64, error) {
	f.mu.Lock()
	f.writing++
	f.maxWriting = max(f.maxWriting, f.writing)
	f.mu.Unlock()
	content, err := io.ReadAll(csv)

	f.mu.Lock()
	defer f.mu.Unlock()
	f.writing--
	if label == f.writeFail {
		return 0, errDelivery
	}
	if string(content) != label {
		return 0, errors.New("別の仕事の中身が渡されました: " + string(content))
	}
	f.written = append(f.written, label)
	return f.rows, err
}

func (f *fakeDelivery) ReadMonth(_ context.Context, table warehouse.Table, month warehouse.Month, w io.Writer) (int64, error) {
	return f.read(table.Name+" "+month.String(), w)
}
func (f *fakeDelivery) ReadAll(_ context.Context, table warehouse.Table, w io.Writer) (int64, error) {
	return f.read(table.Name, w)
}
func (f *fakeDelivery) ReplaceMonth(_ context.Context, table warehouse.Table, month warehouse.Month, csv io.Reader) (int64, error) {
	return f.write(table.Name+" "+month.String(), csv)
}
func (f *fakeDelivery) ReplaceAll(_ context.Context, table warehouse.Table, csv io.Reader) (int64, error) {
	return f.write(table.Name, csv)
}
func (f *fakeDelivery) ReadAggregate(_ context.Context, aggregate warehouse.Aggregate, month warehouse.Month, w io.Writer) (int64, error) {
	return f.read(aggregate.Name+" "+month.String(), w)
}
func (f *fakeDelivery) ReplaceAggregate(_ context.Context, aggregate warehouse.Aggregate, month warehouse.Month, csv io.Reader) (int64, error) {
	return f.write(aggregate.Name+" "+month.String(), csv)
}

// deliveryTasks は、一覧（商品・店舗・会員・カテゴリ・地域）と、日次の表と集計の 2 か月分の仕事。わざと、配る順と違う順に並べる。
func deliveryTasks(t *testing.T) ([]warehouse.Task, []warehouse.AggregateTask) {
	t.Helper()
	var tasks []warehouse.Task
	var aggregates []warehouse.AggregateTask
	for _, text := range []string{"2026-08", "2026-09"} {
		month, err := warehouse.ParseMonth(text)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"sales_daily", "member_visits"} {
			tasks = append(tasks, warehouse.Task{Table: table(t, name), Month: month})
		}
		aggregates = append(aggregates, warehouse.AggregateTask{Aggregate: warehouse.Aggregate{Name: "agg_store_month"}, Month: month})
	}
	for _, name := range []string{"products", "stores", "members", "categories", "regions"} {
		tasks = append(tasks, warehouse.Task{Table: table(t, name)})
	}
	return tasks, aggregates
}

// T-326: 配る順は、一覧（地域 → 店舗、カテゴリ → 商品、会員）→ 日次の表 → 集計の表。読むのは並行、DB に書くのは 1 本
func TestDeliverWritesListsFirstThenDailyThenAggregates(t *testing.T) {
	tasks, aggregates := deliveryTasks(t)
	fake := &fakeDelivery{rows: 2}

	rows, err := warehouse.Deliver(context.Background(), fake, fake, tasks, fake, fake, aggregates, 8)
	if err != nil {
		t.Fatal(err)
	}
	if rows != int64(2*(len(tasks)+len(aggregates))) || len(fake.written) != len(tasks)+len(aggregates) {
		t.Errorf("配った行数 %d、書いた数 %d", rows, len(fake.written))
	}
	if fake.maxWriting != 1 {
		t.Errorf("同時に書いた数: %d（期待は 1）", fake.maxWriting)
	}
	at := func(prefix string) []int {
		var found []int
		for i, label := range fake.written {
			if strings.HasPrefix(label, prefix) {
				found = append(found, i)
			}
		}
		return found
	}
	before := func(first, second string) {
		if slices.Max(at(first)) >= slices.Min(at(second)) {
			t.Errorf("%s より先に %s を書いています: %v", first, second, fake.written)
		}
	}
	before("regions", "stores")
	before("categories", "products")
	for _, list := range []string{"regions", "stores", "categories", "products", "members"} {
		for _, daily := range []string{"sales_daily", "member_visits"} {
			before(list, daily)
		}
	}
	before("sales_daily", "agg_store_month")
	before("member_visits", "agg_store_month")
}

// T-327: 読む・書くのどちらかが失敗したら、次に進まず、表と月を付けたエラーを返す。0 行の月は、DB を変えずに失敗にする
func TestDeliverStopsAndNamesTheTableAndMonth(t *testing.T) {
	cases := []struct {
		name  string
		fake  *fakeDelivery
		want  string
		cause error
	}{
		{"一覧を読むのが失敗", &fakeDelivery{rows: 2, readFail: "regions"}, "regions", errDelivery},
		{"日次を書くのが失敗", &fakeDelivery{rows: 2, writeFail: "sales_daily 2026-09"}, "sales_daily 2026-09", errDelivery},
		{"集計を読むのが失敗", &fakeDelivery{rows: 2, readFail: "agg_store_month 2026-08"}, "agg_store_month 2026-08", errDelivery},
		{"0 行", &fakeDelivery{rows: 0}, "0 行", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tasks, aggregates := deliveryTasks(t)
			_, err := warehouse.Deliver(context.Background(), c.fake, c.fake, tasks, c.fake, c.fake, aggregates, 4)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("エラー: %v（%q を含むはず）", err, c.want)
			}
			if c.cause != nil && !errors.Is(err, c.cause) {
				t.Errorf("元の理由が残っていません: %v", err)
			}
			if c.fake.rows == 0 && len(c.fake.written) != 0 {
				t.Errorf("0 行なのに書きました: %v", c.fake.written)
			}
			if strings.HasPrefix(c.want, "regions") && len(c.fake.written) > 3 {
				t.Errorf("一覧で失敗したのに、先に進みました: %v", c.fake.written)
			}
		})
	}
}
