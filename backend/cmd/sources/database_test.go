package main

import (
	"bytes"
	"strings"
	"testing"
)

// T-354: sources -database は、接続先を環境変数で受け取る。-dir・-bucket・-prefix とは、同時に指定できない
func TestParseArgsAcceptsTheSourceDatabaseAlone(t *testing.T) {
	var usage bytes.Buffer
	got, err := parseArgs([]string{"-database", "-systems", "members"}, &usage)
	if err != nil {
		t.Fatalf("%v: %s", err, usage.String())
	}
	if !got.Database || got.Dir != "" || got.Bucket != "" || len(got.Systems) != 1 {
		t.Errorf("読んだ指定: %+v", got)
	}

	for _, args := range [][]string{
		{"-database", "-dir", "d"},
		{"-database", "-bucket", "b"},
		{"-database", "-prefix", "p"},
		{"-database", "postgres://user@host/db"},
	} {
		var usage bytes.Buffer
		if _, err := parseArgs(args, &usage); err == nil {
			t.Errorf("%v: 成功になりました", args)
		}
		if !strings.Contains(usage.String(), "使い方") {
			t.Errorf("%v: 使い方が出ていません", args)
		}
	}
}
