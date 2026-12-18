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
