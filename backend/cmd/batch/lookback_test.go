package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"storechat/internal/warehouse"
)

// tableSpans は、表の名前ごとの期間を答える。無い表は、データがない。
type tableSpans map[string][2]string

func (s tableSpans) Span(_ context.Context, table warehouse.Table) (warehouse.Month, warehouse.Month, bool, error) {
	span, ok := s[table.Name]
	if !ok {
		return warehouse.Month{}, warehouse.Month{}, false, nil
	}
	first, err := warehouse.ParseMonth(span[0])
	if err != nil {
		return warehouse.Month{}, warehouse.Month{}, false, err
	}
	last, err := warehouse.ParseMonth(span[1])
	return first, last, true, err
}

// T-541: -latest に -lookback 1 を付けると、最後の月と、その前の月を流す。前の月にデータがない表は、最後の月だけ。一覧の表は 1 回ずつ
func TestLookbackAlsoRunsTheMonthBeforeTheLatest(t *testing.T) {
	spans := tableSpans{
		"sales_daily":     {"2025-10", "2026-01"}, // 年をまたぐ
		"inventory_daily": {"2026-01", "2026-01"},
	}
	for _, c := range []struct {
		name            string
		options         runOptions
		tables, monthly string
	}{
		{"前の月も", runOptions{LatestOnly: true, Lookback: 1}, "sales_daily 2025-12, sales_daily 2026-01, inventory_daily 2026-01", "2025-12 2026-01"},
		{"最後の月だけ", runOptions{LatestOnly: true}, "sales_daily 2026-01, inventory_daily 2026-01", "2026-01"},
	} {
		t.Run(c.name, func(t *testing.T) {
			tasks, aggregates, err := planSource(context.Background(), spans, c.options)
			if err != nil {
				t.Fatal(err)
			}
			var monthly []string
			lists := 0
			for _, task := range tasks {
				if task.Table.Whole {
					lists++
				} else {
					monthly = append(monthly, task.Table.Name+" "+task.Month.String())
				}
			}
			if got := strings.Join(monthly, ", "); got != c.tables {
				t.Errorf("月ごとの表:\n%s\n期待:\n%s", got, c.tables)
			}
			if lists != 7 {
				t.Errorf("一覧の表: %d", lists)
			}
			var months []string
			for _, task := range aggregates {
				if task.Aggregate.Name == warehouse.Aggregates[0].Name {
					months = append(months, task.Month.String())
				}
			}
			if got := strings.Join(months, " "); got != c.monthly {
				t.Errorf("集計の月: %s（期待は %s）", got, c.monthly)
			}
		})
	}
}

// T-542: -lookback は -latest と一緒に使う。省くと 0。-latest がない・負の数・local では、使い方を出して失敗で終わる
func TestLookbackNeedsLatest(t *testing.T) {
	var usage bytes.Buffer
	options, err := parseStageArgs("run", []string{"-latest", "-lookback", "1"}, &usage)
	if err != nil || !options.LatestOnly || options.Lookback != 1 {
		t.Errorf("読んだ指定: %+v %v", options, err)
	}
	if options, err = parseStageArgs("run", []string{"-latest"}, &usage); err != nil || options.Lookback != 0 {
		t.Errorf("省いたとき: %+v %v", options, err)
	}
	for _, c := range []struct {
		command string
		args    []string
	}{
		{"run", []string{"-lookback", "1"}},
		{"run", []string{"-latest", "-lookback", "-1"}},
		{"local", []string{"-latest", "-lookback", "1"}},
	} {
		usage.Reset()
		if _, err := parseStageArgs(c.command, c.args, &usage); err == nil || !strings.Contains(usage.String(), "-lookback") {
			t.Errorf("%s %v: %v\n%s", c.command, c.args, err, usage.String())
		}
	}
}
