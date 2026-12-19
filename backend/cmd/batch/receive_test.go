package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

// T-349: receive は、-workers（既定 4）と -latest を読み、レジの API の場所を POS_API_URL で受け取る
func TestParseReceiveArgsAndURL(t *testing.T) {
	var usage bytes.Buffer
	options, err := parseStageArgs("receive", []string{"-workers", "2", "-latest"}, &usage)
	if err != nil || options.Workers != 2 || !options.LatestOnly {
		t.Errorf("読んだ指定: %+v %v", options, err)
	}
	if _, err := parseStageArgs("receive", []string{"extra"}, &usage); err == nil || !strings.Contains(usage.String(), "batch receive") {
		t.Errorf("知らない引数: %v %q", err, usage.String())
	}
	url, err := posAPIURL(func(string) string { return "https://pos.example" })
	if err != nil || url != "https://pos.example" {
		t.Errorf("場所: %q %v", url, err)
	}
	if _, err := posAPIURL(func(string) string { return "" }); err == nil || !strings.Contains(err.Error(), "POS_API_URL") {
		t.Errorf("エラー: %v", err)
	}
}

// T-349: run は、POS_API_URL があるとき、載せる前に受け取るを流す。無いときは飛ばす
func TestRunReceivesFirstOnlyWhenTheRegisterIsGiven(t *testing.T) {
	for url, want := range map[string]string{
		"https://pos.example": "receive → load → aggregate → deliver → check",
		"":                    "load → aggregate → deliver → check",
	} {
		var order []string
		stage := func(name string) func(context.Context) error {
			return func(context.Context) error {
				order = append(order, name)
				return nil
			}
		}
		run := newPipeline(func(string) string { return url },
			stage("receive"), stage("load"), stage("aggregate"), stage("deliver"), stage("check"))
		if err := run.run(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(order, " → "); got != want {
			t.Errorf("POS_API_URL=%q: %s（期待は %s）", url, got, want)
		}
	}
}
