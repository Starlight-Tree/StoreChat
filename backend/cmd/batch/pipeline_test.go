package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"storechat/internal/warehouse"
)

// T-265: aggregate・write-back・verify・run は、-workers（既定 4）と -latest を読む
func TestParseStageArgsReadsWorkersAndLatest(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		wantWork   int
		wantLatest bool
	}{
		{"何も指定しない", nil, 4, false},
		{"並行の数と最後の月だけ", []string{"-workers", "8", "-latest"}, 8, true},
		{"並行の数だけ", []string{"-workers", "1"}, 1, false},
		{"最後の月だけ", []string{"-latest"}, 4, true},
	}
	for _, command := range []string{"aggregate", "write-back", "verify", "run"} {
		for _, c := range cases {
			t.Run(command+" "+c.name, func(t *testing.T) {
				var usage bytes.Buffer

				options, err := parseStageArgs(command, c.args, &usage)
				if err != nil {
					t.Fatal(err)
				}
				if options.Workers != c.wantWork || options.LatestOnly != c.wantLatest {
					t.Errorf("読んだ指定: 並行 %d、最後の月だけ %v（期待は %d、%v）", options.Workers, options.LatestOnly, c.wantWork, c.wantLatest)
				}
				if usage.Len() != 0 {
					t.Errorf("正しい指定なのに、使い方を出しました:\n%s", usage.String())
				}
			})
		}
	}
}

// T-265: 知らない引数・1 未満や整数でない -workers は、使い方を出して失敗で終わる
func TestParseStageArgsRefusesWithUsage(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"知らない引数", []string{"extra"}},
		{"知らない指定", []string{"-month", "2026-09"}},
		{"0", []string{"-workers", "0"}},
		{"整数でない", []string{"-workers", "many"}},
	}
	for _, command := range []string{"aggregate", "write-back", "verify", "run"} {
		for _, c := range cases {
			t.Run(command+" "+c.name, func(t *testing.T) {
				var usage bytes.Buffer

				if _, err := parseStageArgs(command, c.args, &usage); err == nil {
					t.Fatal("失敗になりませんでした")
				}
				for _, want := range []string{"batch " + command, "-workers", "-latest"} {
					if !strings.Contains(usage.String(), want) {
						t.Errorf("使い方に %q がありません:\n%s", want, usage.String())
					}
				}
			})
		}
	}
}

// T-287: local は、-workers（既定 4）と -latest を読む
func TestParseLocalArgsReadsWorkersAndLatest(t *testing.T) {
	cases := []struct {
		name       string
		args       []string
		wantWork   int
		wantLatest bool
	}{
		{"何も指定しない", nil, 4, false},
		{"並行の数と最後の月だけ", []string{"-workers", "2", "-latest"}, 2, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var usage bytes.Buffer

			options, err := parseStageArgs("local", c.args, &usage)
			if err != nil {
				t.Fatal(err)
			}
			if options.Workers != c.wantWork || options.LatestOnly != c.wantLatest {
				t.Errorf("読んだ指定: 並行 %d、最後の月だけ %v（期待は %d、%v）", options.Workers, options.LatestOnly, c.wantWork, c.wantLatest)
			}
			if usage.Len() != 0 {
				t.Errorf("正しい指定なのに、使い方を出しました:\n%s", usage.String())
			}
		})
	}
}

// T-287: local の知らない引数・1 未満の -workers は、使い方（batch local の行つき）を出して失敗で終わる
func TestParseLocalArgsRefusesWithUsage(t *testing.T) {
	for _, args := range [][]string{{"extra"}, {"-workers", "0"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var usage bytes.Buffer

			if _, err := parseStageArgs("local", args, &usage); err == nil {
				t.Fatal("失敗になりませんでした")
			}
			for _, want := range []string{"batch local", "-workers", "-latest"} {
				if !strings.Contains(usage.String(), want) {
					t.Errorf("使い方に %q がありません:\n%s", want, usage.String())
				}
			}
		})
	}
}

// recordedPipeline は、4 つの段を、流した順に記録する偽物。failing の段は、boom で失敗する。
func recordedPipeline(failing string, boom error) (pipeline, *[]string) {
	var order []string
	stage := func(name string) func(context.Context) error {
		return func(context.Context) error {
			order = append(order, name)
			if name == failing {
				return boom
			}
			return nil
		}
	}
	return pipeline{export: stage("export"), aggregate: stage("aggregate"), writeBack: stage("write-back"), verify: stage("verify")}, &order
}

// T-266: run は、写す → 集計する → 戻す → 突き合わせ の順に流す
func TestPipelineRunsExportAggregateWriteBackVerifyInOrder(t *testing.T) {
	pipeline, order := recordedPipeline("", nil)

	if err := pipeline.run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(*order, " → "); got != "export → aggregate → write-back → verify" {
		t.Errorf("流した順: %s", got)
	}
}

// T-266: どこかが失敗したら、次に進まず失敗で終わる。どの段で失敗したかが分かる
func TestPipelineStopsAtTheFirstFailedStage(t *testing.T) {
	boom := errors.New("BigQuery に届きません")
	cases := []struct {
		failing   string
		wantOrder string
		wantStage string
	}{
		{"export", "export", "写す"},
		{"aggregate", "export → aggregate", "集計する"},
		{"write-back", "export → aggregate → write-back", "戻す"},
		{"verify", "export → aggregate → write-back → verify", "突き合わせ"},
	}
	for _, c := range cases {
		t.Run(c.failing, func(t *testing.T) {
			pipeline, order := recordedPipeline(c.failing, boom)

			err := pipeline.run(context.Background())

			if !errors.Is(err, boom) {
				t.Fatalf("元の理由が残っていません: %v", err)
			}
			if !strings.Contains(err.Error(), c.wantStage) {
				t.Errorf("エラーに段の名前 %q がありません: %v", c.wantStage, err)
			}
			if got := strings.Join(*order, " → "); got != c.wantOrder {
				t.Errorf("流した順: %s（期待は %s で止まる）", got, c.wantOrder)
			}
		})
	}
}

// fakeVerifier は、集計と月ごとに、決めた数の違いを返す偽物。
type fakeVerifier map[string]int64

func (f fakeVerifier) Verify(_ context.Context, aggregate warehouse.Aggregate, month warehouse.Month) (int64, error) {
	return f[aggregate.Name+" "+month.String()], nil
}

func verifyTasks(t *testing.T) []warehouse.AggregateTask {
	t.Helper()
	var tasks []warehouse.AggregateTask
	for _, text := range []string{"2026-02", "2026-03", "2026-04"} {
		month, err := warehouse.ParseMonth(text)
		if err != nil {
			t.Fatal(err)
		}
		tasks = append(tasks, warehouse.AggregateTask{Aggregate: warehouse.Aggregate{Name: "agg_store_month"}, Month: month})
	}
	return tasks
}

// T-266: 突き合わせで違いがあったら、失敗で終わる。どの集計の、どの月が、何行違うかが分かる
func TestVerifyAggregatesFailsWhenTheAggregatesDiffer(t *testing.T) {
	verifier := fakeVerifier{"agg_store_month 2026-03": 2}

	err := verifyAggregates(context.Background(), verifier, verifyTasks(t), 2)

	if err == nil {
		t.Fatal("違いがあるのに、成功を返しました")
	}
	for _, want := range []string{"agg_store_month", "2026-03", "2"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("エラーに %q がありません: %v", want, err)
		}
	}
	if strings.Contains(err.Error(), "2026-02") {
		t.Errorf("違いのない月 2026-02 が、エラーに出ています: %v", err)
	}
}

// T-266: 突き合わせで違いがなければ、成功で終わる
func TestVerifyAggregatesPassesWithoutDifferences(t *testing.T) {
	if err := verifyAggregates(context.Background(), fakeVerifier{}, verifyTasks(t), 2); err != nil {
		t.Fatal(err)
	}
}
