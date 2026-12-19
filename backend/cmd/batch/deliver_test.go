package main

import (
	"bytes"
	"strings"
	"testing"
)

// T-329: deliver は、-workers（既定 4）と -latest を読む。知らない引数は、使い方を出して失敗で終わる
func TestParseDeliverArgs(t *testing.T) {
	var usage bytes.Buffer
	options, err := parseStageArgs("deliver", []string{"-workers", "2", "-latest"}, &usage)
	if err != nil || options.Workers != 2 || !options.LatestOnly {
		t.Errorf("読んだ指定: %+v %v", options, err)
	}
	if options, err = parseStageArgs("deliver", nil, &usage); err != nil || options.Workers != 4 || options.LatestOnly {
		t.Errorf("既定: %+v %v", options, err)
	}
	if usage.Len() != 0 {
		t.Errorf("正しい指定なのに、使い方を出しました:\n%s", usage.String())
	}
	for _, args := range [][]string{{"extra"}, {"-workers", "0"}, {"-table", "stores"}} {
		var usage bytes.Buffer
		if _, err := parseStageArgs("deliver", args, &usage); err == nil {
			t.Errorf("%v: 成功になりました", args)
		}
		if !strings.Contains(usage.String(), "batch deliver") {
			t.Errorf("%v: 使い方がありません: %q", args, usage.String())
		}
	}
}
