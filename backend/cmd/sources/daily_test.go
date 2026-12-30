package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

// T-757: sources -database -daily は、前の日（日本時間）まで足す。-until で日を決められる
func TestParseArgsReadsTheDailyRun(t *testing.T) {
	read := func(args ...string) options {
		t.Helper()
		var usage bytes.Buffer
		got, err := parseArgs(args, &usage)
		if err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return got
	}
	if got := read("-database", "-daily"); !got.Database || !got.Daily || !got.Until.IsZero() || got.Reset {
		t.Errorf("-daily: %+v", got)
	}
	want := time.Date(2026, time.December, 29, 0, 0, 0, 0, time.UTC)
	if got := read("-database", "-daily", "-until", "2026-12-29"); !got.Daily || !got.Until.Equal(want) {
		t.Errorf("-until: %+v", got)
	}
	if got := read("-database", "-reset"); !got.Reset || got.Daily {
		t.Errorf("-reset: %+v", got)
	}

	for _, args := range [][]string{
		{"-daily"},
		{"-dir", "d", "-daily"},
		{"-dir", "d", "-reset"},
		{"-database", "-daily", "-reset"},
		{"-database", "-daily", "-systems", "pos"},
		{"-database", "-until", "2026-12-29"},
		{"-database", "-daily", "-until", "12/29"},
	} {
		var usage bytes.Buffer
		if _, err := parseArgs(args, &usage); err == nil {
			t.Errorf("%v: 成功になりました", args)
		}
		if !strings.Contains(usage.String(), "使い方") {
			t.Errorf("%v: 使い方が出ていません: %q", args, usage.String())
		}
	}
}

// T-757: 前の日は、日本の日付で数える（ジョブの時計は UTC）
func TestYesterdayIsCountedInJapan(t *testing.T) {
	for now, want := range map[string]string{
		"2026-12-30T15:00:04Z": "2026-12-30", // 日本の 12/31 0:00:04
		"2026-12-30T14:59:59Z": "2026-12-29", // 日本の 12/30 23:59:59
		"2026-12-31T16:00:00Z": "2026-12-31", // 日本の 2027-01-01 1:00
	} {
		at, err := time.Parse(time.RFC3339, now)
		if err != nil {
			t.Fatal(err)
		}
		if got := yesterday(at); got.Format(time.RFC3339) != want+"T00:00:00Z" {
			t.Errorf("%s の前の日: %s（%s のはず）", now, got.Format(time.RFC3339), want)
		}
	}
}
