package warehouse_test

import (
	"context"
	"strings"
	"testing"

	"storechat/internal/warehouse"
)

// fakeSpans は、表ごとに決めた期間を返す、DB の代わり。
type fakeSpans map[string]struct {
	first, last string // 空なら、データがない
}

func (s fakeSpans) Span(_ context.Context, table warehouse.Table) (warehouse.Month, warehouse.Month, bool, error) {
	span := s[table.Name]
	if span.first == "" {
		return warehouse.Month{}, warehouse.Month{}, false, nil
	}
	first, err := warehouse.ParseMonth(span.first)
	if err != nil {
		return warehouse.Month{}, warehouse.Month{}, false, err
	}
	last, err := warehouse.ParseMonth(span.last)
	if err != nil {
		return warehouse.Month{}, warehouse.Month{}, false, err
	}
	return first, last, true, nil
}

func describe(tasks []warehouse.Task) string {
	var lines []string
	for _, task := range tasks {
		lines = append(lines, task.Table.Name+" "+task.Month.String())
	}
	return strings.Join(lines, ", ")
}

// T-242: 写す仕事は、表ごとに、DB のデータがある最初の月から最後の月まで作る。「最後の月だけ」の指定では最後の月だけ。データがない表は作らない
func TestPlanMakesATaskForEveryMonthOfEveryTableWithData(t *testing.T) {
	tables := []warehouse.Table{{Name: "sales_daily"}, {Name: "inventory_daily"}, {Name: "member_visits"}}
	spans := fakeSpans{
		"sales_daily":     {first: "2026-08", last: "2026-10"},
		"inventory_daily": {first: "2026-09", last: "2026-09"},
		// member_visits は、データがない
	}
	cases := []struct {
		name       string
		latestOnly bool
		want       string
	}{
		{
			name: "全期間",
			want: "sales_daily 2026-08, sales_daily 2026-09, sales_daily 2026-10, inventory_daily 2026-09",
		},
		{
			name:       "最後の月だけ",
			latestOnly: true,
			want:       "sales_daily 2026-10, inventory_daily 2026-09",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tasks, err := warehouse.Plan(context.Background(), spans, tables, c.latestOnly)
			if err != nil {
				t.Fatal(err)
			}
			if got := describe(tasks); got != c.want {
				t.Errorf("仕事:\n%s\n期待:\n%s", got, c.want)
			}
		})
	}
}

// recordingSpans は、期間を尋ねられた表の名前を覚える。
type recordingSpans struct {
	spans fakeSpans
	asked []string
}

func (r *recordingSpans) Span(ctx context.Context, table warehouse.Table) (warehouse.Month, warehouse.Month, bool, error) {
	r.asked = append(r.asked, table.Name)
	return r.spans.Span(ctx, table)
}

// T-253: 一覧の表は、期間を尋ねずに、1 つずつ作る。「最後の月だけ」の指定でも作る
func TestPlanMakesOneTaskForEachMasterTableWithoutAskingForItsSpan(t *testing.T) {
	tables := []warehouse.Table{{Name: "sales_daily"}, {Name: "stores", Whole: true}, {Name: "products", Whole: true}}
	cases := []struct {
		name       string
		latestOnly bool
		want       string
	}{
		{"全期間", false, "sales_daily 2026-09, sales_daily 2026-10, stores, products"},
		{"最後の月だけ", true, "sales_daily 2026-10, stores, products"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			spans := &recordingSpans{spans: fakeSpans{"sales_daily": {first: "2026-09", last: "2026-10"}}}
			tasks, err := warehouse.Plan(context.Background(), spans, tables, c.latestOnly)
			if err != nil {
				t.Fatal(err)
			}
			var labels []string
			for _, task := range tasks {
				if task.Table.Whole {
					labels = append(labels, task.Table.Name) // 一覧の仕事に、月はない
				} else {
					labels = append(labels, task.Table.Name+" "+task.Month.String())
				}
			}
			if got := strings.Join(labels, ", "); got != c.want {
				t.Errorf("仕事:\n%s\n期待:\n%s", got, c.want)
			}
			if got := strings.Join(spans.asked, ","); got != "sales_daily" {
				t.Errorf("期間を尋ねた表: %q（期待は sales_daily だけ）", got)
			}
		})
	}
}
