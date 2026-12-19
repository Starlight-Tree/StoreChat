package main

import (
	"bytes"
	"strings"
	"testing"

	"storechat/internal/warehouse"
)

// T-322: load は、表と月を 1 つ読む（一覧の表は、-month なし）。load-all と check は、-workers（既定 4）と -latest を読む
func TestParseLandingArgs(t *testing.T) {
	var usage bytes.Buffer
	task, err := parseLoadArgs([]string{"-table", "sales_daily", "-month", "2026-09"}, &usage)
	if err != nil {
		t.Fatal(err)
	}
	if task.Table.Name != "sales_daily" || task.Table.System != warehouse.SystemPOS || task.Month.String() != "2026-09" {
		t.Errorf("読んだ仕事: %+v", task)
	}
	if task, err := parseLoadArgs([]string{"-table", "members"}, &usage); err != nil || !task.Table.Whole {
		t.Errorf("一覧の表: %+v %v", task, err)
	}
	for _, command := range []string{"load-all", "check"} {
		options, err := parseStageArgs(command, []string{"-workers", "8", "-latest"}, &usage)
		if err != nil || options.Workers != 8 || !options.LatestOnly {
			t.Errorf("%s: %+v %v", command, options, err)
		}
		if options, err = parseStageArgs(command, nil, &usage); err != nil || options.Workers != 4 || options.LatestOnly {
			t.Errorf("%s の既定: %+v %v", command, options, err)
		}
	}
	if usage.Len() != 0 {
		t.Errorf("正しい指定なのに、使い方を出しました:\n%s", usage.String())
	}
}

// T-322: 足りない引数・知らない引数は、使い方を出して失敗で終わる
func TestParseLandingArgsRefusesWithUsage(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"-table", "sales_daily"},
		{"-month", "2026-09"},
		{"-table", "stores", "-month", "2026-09"},
		{"-table", "unknown", "-month", "2026-09"},
		{"-table", "sales_daily", "-month", "2026-9"},
		{"-table", "sales_daily", "-month", "2026-09", "extra"},
	} {
		var usage bytes.Buffer
		if _, err := parseLoadArgs(args, &usage); err == nil {
			t.Errorf("load %v: 成功になりました", args)
		}
		if !strings.Contains(usage.String(), "batch load -table") {
			t.Errorf("load %v: 使い方がありません: %q", args, usage.String())
		}
	}
	for _, command := range []string{"load-all", "check"} {
		for _, args := range [][]string{{"extra"}, {"-workers", "0"}, {"-table", "stores"}} {
			var usage bytes.Buffer
			if _, err := parseStageArgs(command, args, &usage); err == nil {
				t.Errorf("%s %v: 成功になりました", command, args)
			}
			if !strings.Contains(usage.String(), "batch "+command) {
				t.Errorf("%s %v: 使い方がありません: %q", command, args, usage.String())
			}
		}
	}
}

// T-322: 置き場は、LANDING_BUCKET で受け取る。無ければ、失敗にする
func TestLandingBucketComesFromTheEnvironment(t *testing.T) {
	env := map[string]string{"LANDING_BUCKET": "project-storechat-landing"}
	bucket, err := landingBucket(func(name string) string { return env[name] })
	if err != nil || bucket != "project-storechat-landing" {
		t.Errorf("置き場: %q %v", bucket, err)
	}
	if _, err := landingBucket(func(string) string { return "" }); err == nil || !strings.Contains(err.Error(), "LANDING_BUCKET") {
		t.Errorf("エラー: %v", err)
	}
}
