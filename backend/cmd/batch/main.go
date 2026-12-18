// batch は、日次の集計の入口（docs/adr/0042-warehouse-batch.md）。
//
//	batch export -table 表 -month 年-月   DB の表の 1 か月分を、BigQuery に写す
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"storechat/internal/logging"
	"storechat/internal/warehouse"
)

const usageText = `使い方:
  batch export -table 表 -month 年-月

  -table  写す表（例: sales_daily）
  -month  写す月（例: 2026-09）
`

func main() {
	logging.Setup()
	args := os.Args[1:]
	if len(args) == 0 || args[0] != "export" {
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}
	task, err := parseExportArgs(args[1:], os.Stderr)
	if err != nil {
		os.Exit(2)
	}
	if err := export(context.Background(), task); err != nil {
		logging.Fatal(err)
	}
}

// parseExportArgs は、export に続く引数（-table と -month）を読む。
// 足りないとき、知らない表、月でない文字は、理由と使い方を usage に書いて、失敗にする。
func parseExportArgs(args []string, usage io.Writer) (warehouse.Task, error) {
	task, err := readExportArgs(args)
	if err != nil {
		fmt.Fprintf(usage, "エラー: %v\n\n%s", err, usageText)
		return warehouse.Task{}, err
	}
	return task, nil
}

func readExportArgs(args []string) (warehouse.Task, error) {
	flags := flag.NewFlagSet("export", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // 使い方は、こちらで出す
	tableName := flags.String("table", "", "")
	monthText := flags.String("month", "", "")
	if err := flags.Parse(args); err != nil {
		return warehouse.Task{}, err
	}
	if flags.NArg() > 0 {
		return warehouse.Task{}, fmt.Errorf("知らない引数です: %s", strings.Join(flags.Args(), " "))
	}
	if *tableName == "" {
		return warehouse.Task{}, errors.New("-table を指定してください")
	}
	table, err := warehouse.ParseTable(*tableName)
	if err != nil {
		return warehouse.Task{}, err
	}
	if *monthText == "" {
		return warehouse.Task{}, errors.New("-month を指定してください")
	}
	month, err := warehouse.ParseMonth(*monthText)
	if err != nil {
		return warehouse.Task{}, err
	}
	return warehouse.Task{Table: table, Month: month}, nil
}

// export は、仕事 1 つを写す。DB と BigQuery への接続は、まだ作っていない。
func export(_ context.Context, task warehouse.Task) error {
	return fmt.Errorf("%s %s: DB と BigQuery への接続は、まだ作っていません", task.Table.Name, task.Month)
}
