package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"storechat/internal/warehouse"
)

// T-240: export は、表（-table）と月（-month）を読む
func TestParseExportArgsReadsTheTableAndMonth(t *testing.T) {
	var usage bytes.Buffer

	task, err := parseExportArgs([]string{"-table", "sales_daily", "-month", "2026-09"}, &usage)
	if err != nil {
		t.Fatal(err)
	}
	if task.Table.Name != "sales_daily" || task.Month.String() != "2026-09" {
		t.Errorf("読んだ仕事: %s %s", task.Table.Name, task.Month)
	}
	if usage.Len() != 0 {
		t.Errorf("正しい指定なのに、使い方を出しました:\n%s", usage.String())
	}
}

// T-240: 足りない・知らない表・月でない文字は、使い方を出して失敗で終わる
func TestParseExportArgsRefusesWithUsage(t *testing.T) {
	cases := []struct {
		name string
		args []string
		// 失敗の理由として、エラーに含まれるはずの言葉（指定がなければ空）
		reason string
		// 月でない文字のときだけ、元の理由（ErrInvalidMonth）が辿れる
		invalidMonth bool
	}{
		{name: "何も指定しない", args: nil},
		{name: "表がない", args: []string{"-month", "2026-09"}},
		{name: "月がない", args: []string{"-table", "sales_daily"}},
		{name: "知らない表", args: []string{"-table", "users", "-month", "2026-09"}, reason: "users"},
		{name: "月でない文字", args: []string{"-table", "sales_daily", "-month", "last-month"}, reason: "last-month", invalidMonth: true},
		{name: "月の桁が足りない", args: []string{"-table", "sales_daily", "-month", "2026-9"}, reason: "2026-9", invalidMonth: true},
		{name: "日まで書いてある", args: []string{"-table", "sales_daily", "-month", "2026-09-01"}, reason: "2026-09-01", invalidMonth: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var usage bytes.Buffer

			_, err := parseExportArgs(c.args, &usage)
			if err == nil {
				t.Fatal("失敗になりませんでした")
			}
			if c.reason != "" && !strings.Contains(err.Error(), c.reason) {
				t.Errorf("エラーに %q がありません: %v", c.reason, err)
			}
			if c.invalidMonth && !errors.Is(err, warehouse.ErrInvalidMonth) {
				t.Errorf("月の誤りとして辿れません: %v", err)
			}
			for _, want := range []string{"-table", "-month"} {
				if !strings.Contains(usage.String(), want) {
					t.Errorf("使い方に %q がありません:\n%s", want, usage.String())
				}
			}
		})
	}
}

// T-248: export-all は、-workers（既定 4）と -latest を読む
func TestParseExportAllArgsReadsWorkersAndLatest(t *testing.T) {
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
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var usage bytes.Buffer

			options, err := parseExportAllArgs(c.args, &usage)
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

// T-248: 1 未満・整数でない -workers は、使い方を出して失敗で終わる
func TestParseExportAllArgsRefusesWithUsage(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"0", []string{"-workers", "0"}},
		{"負の数", []string{"-workers", "-1"}},
		{"整数でない", []string{"-workers", "many"}},
		{"小数", []string{"-workers", "1.5"}},
		{"知らない引数", []string{"extra"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var usage bytes.Buffer

			if _, err := parseExportAllArgs(c.args, &usage); err == nil {
				t.Fatal("失敗になりませんでした")
			}
			for _, want := range []string{"-workers", "-latest"} {
				if !strings.Contains(usage.String(), want) {
					t.Errorf("使い方に %q がありません:\n%s", want, usage.String())
				}
			}
		})
	}
}

// T-254: export は、一覧の表（店舗・商品・カテゴリ）を、-month なしで受け付ける
func TestParseExportArgsReadsAMasterTableWithoutMonth(t *testing.T) {
	for _, name := range []string{"stores", "products", "categories"} {
		t.Run(name, func(t *testing.T) {
			var usage bytes.Buffer

			task, err := parseExportArgs([]string{"-table", name}, &usage)
			if err != nil {
				t.Fatal(err)
			}
			if task.Table.Name != name || !task.Table.Whole {
				t.Errorf("読んだ仕事: %+v（期待は丸ごと写す %s）", task.Table, name)
			}
			if usage.Len() != 0 {
				t.Errorf("正しい指定なのに、使い方を出しました:\n%s", usage.String())
			}
		})
	}
}

// T-254: 一覧の表に -month があるときは、使い方を出して失敗で終わる（一覧の表は、月で分けない）
func TestParseExportArgsRefusesAMonthForAMasterTable(t *testing.T) {
	var usage bytes.Buffer

	_, err := parseExportArgs([]string{"-table", "stores", "-month", "2026-09"}, &usage)
	if err == nil {
		t.Fatal("失敗になりませんでした")
	}
	for _, want := range []string{"stores", "-month"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("エラーに %q がありません: %v", want, err)
		}
	}
	for _, want := range []string{"-table", "-month"} {
		if !strings.Contains(usage.String(), want) {
			t.Errorf("使い方に %q がありません:\n%s", want, usage.String())
		}
	}
}
