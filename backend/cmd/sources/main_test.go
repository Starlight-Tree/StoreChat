package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"storechat/internal/warehouse"
)

// T-310
func TestParseArgsReadsWhereAndWhichSystems(t *testing.T) {
	all := warehouse.Systems
	cases := []struct {
		args []string
		want options
	}{
		{[]string{"-dir", "/tmp/landing"}, options{Dir: "/tmp/landing", Systems: all}},
		{[]string{"-bucket", "landing"}, options{Bucket: "landing", Systems: all}},
		{[]string{"-bucket", "landing", "-prefix", "try/1"}, options{Bucket: "landing", Prefix: "try/1", Systems: all}},
		{[]string{"-dir", "d", "-systems", "pos"}, options{Dir: "d", Systems: []warehouse.System{warehouse.SystemPOS}}},
		{[]string{"-dir", "d", "-systems", "inventory,members"},
			options{Dir: "d", Systems: []warehouse.System{warehouse.SystemInventory, warehouse.SystemMembers}}},
	}
	for _, c := range cases {
		var usage bytes.Buffer
		got, err := parseArgs(c.args, &usage)
		if err != nil {
			t.Errorf("%v: %v", c.args, err)
			continue
		}
		if got.Dir != c.want.Dir || got.Bucket != c.want.Bucket || got.Prefix != c.want.Prefix || !slices.Equal(got.Systems, c.want.Systems) {
			t.Errorf("%v: %+v（欲しいのは %+v）", c.args, got, c.want)
		}
		if usage.Len() != 0 {
			t.Errorf("%v: 使い方が出ました: %s", c.args, usage.String())
		}
	}
}

// T-310
func TestParseArgsRejectsWithUsage(t *testing.T) {
	for _, args := range [][]string{
		nil,
		{"-systems", "pos"},
		{"-dir", "d", "-bucket", "b"},
		{"-dir", "d", "-prefix", "p"},
		{"-dir", "d", "-systems", "accounting"},
		{"-dir", "d", "-systems", "pos,accounting"},
		{"-dir", "d", "-systems", ""},
		{"-dir", "d", "extra"},
		{"-unknown"},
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
