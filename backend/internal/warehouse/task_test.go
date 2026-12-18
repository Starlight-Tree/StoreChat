package warehouse_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"storechat/internal/warehouse"
)

// fakeSource は、決まった CSV を返す、DB の代わり。
type fakeSource struct {
	csv   string
	rows  int64
	err   error // 読むのに失敗するときの理由
	table string
	month string
}

func (s *fakeSource) ReadMonth(_ context.Context, table warehouse.Table, month warehouse.Month, w io.Writer) (int64, error) {
	s.table, s.month = table.Name, month.String()
	if s.err != nil {
		return 0, s.err
	}
	if _, err := io.WriteString(w, s.csv); err != nil {
		return 0, err
	}
	return s.rows, nil
}

// fakeDestination は、受け取ったものを覚える、分析用の置き場の代わり。
type fakeDestination struct {
	rows  int64 // 載った行数として返す値
	err   error // 載せるのに失敗するときの理由
	table string
	month string
	csv   string
	calls int
}

func (d *fakeDestination) ReplaceMonth(_ context.Context, table warehouse.Table, month warehouse.Month, csv io.Reader) (int64, error) {
	d.calls++
	d.table, d.month = table.Name, month.String()
	if d.err != nil {
		return 0, d.err
	}
	body, err := io.ReadAll(csv)
	if err != nil {
		return 0, err
	}
	d.csv = string(body)
	return d.rows, nil
}

func september(t *testing.T) warehouse.Task {
	t.Helper()
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	return warehouse.Task{Table: warehouse.Table{Name: "sales_daily"}, Month: month}
}

// T-236: 写す仕事は、DB から読んだ 1 か月分を、分析用の置き場の同じ表・同じ月に渡し、写した行数を返す
func TestExportHandsTheMonthToTheSameTableAndMonth(t *testing.T) {
	const csv = "2026-09-01,1,101,10,200,2000,false\n2026-09-30,1,102,4,150,600,false\n"
	source := &fakeSource{csv: csv, rows: 2}
	destination := &fakeDestination{rows: 2}

	rows, err := warehouse.Export(context.Background(), source, destination, september(t))
	if err != nil {
		t.Fatal(err)
	}
	if rows != 2 {
		t.Errorf("写した行数: %d（期待は 2）", rows)
	}
	if source.table != "sales_daily" || source.month != "2026-09" {
		t.Errorf("読んだ表と月: %s %s", source.table, source.month)
	}
	if destination.calls != 1 || destination.table != "sales_daily" || destination.month != "2026-09" {
		t.Errorf("載せた回数 %d、表と月: %s %s", destination.calls, destination.table, destination.month)
	}
	if destination.csv != csv {
		t.Errorf("載せた CSV:\n%s\n期待:\n%s", destination.csv, csv)
	}
}

// T-237: 読むのに失敗したら、表と月を付けたエラーを返し、その月を置き換えない
func TestExportNamesTheTableAndMonthWhenReadingFails(t *testing.T) {
	boom := errors.New("DB に届きません")
	destination := &fakeDestination{}

	_, err := warehouse.Export(context.Background(), &fakeSource{err: boom}, destination, september(t))
	if !errors.Is(err, boom) {
		t.Fatalf("元の理由が残っていません: %v", err)
	}
	for _, want := range []string{"sales_daily", "2026-09"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("エラーに %q がありません: %v", want, err)
		}
	}
	if destination.calls != 0 {
		t.Errorf("読むのに失敗したのに、%d 回載せました", destination.calls)
	}
}

// T-237: 載せるのに失敗したら、表と月を付けたエラーを返す
func TestExportNamesTheTableAndMonthWhenLoadingFails(t *testing.T) {
	boom := errors.New("BigQuery が断りました")

	_, err := warehouse.Export(context.Background(), &fakeSource{rows: 2}, &fakeDestination{err: boom}, september(t))
	if !errors.Is(err, boom) {
		t.Fatalf("元の理由が残っていません: %v", err)
	}
	for _, want := range []string{"sales_daily", "2026-09"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("エラーに %q がありません: %v", want, err)
		}
	}
}

// T-237: 読んだ行数と載った行数が違うときは、失敗にして、表と月と 2 つの行数を伝える
func TestExportFailsWhenTheRowCountsDiffer(t *testing.T) {
	_, err := warehouse.Export(context.Background(), &fakeSource{rows: 3}, &fakeDestination{rows: 2}, september(t))
	if err == nil {
		t.Fatal("行数が違うのに、成功になりました")
	}
	for _, want := range []string{"sales_daily", "2026-09", "3", "2"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("エラーに %q がありません: %v", want, err)
		}
	}
}
