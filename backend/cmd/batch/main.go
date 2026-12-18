// batch は、日次の集計の入口（docs/adr/0042-warehouse-batch.md）。
//
//	batch export -table 表 -month 年-月         DB の表の 1 か月分を、BigQuery に写す（一覧の表は、-month なしで丸ごと）
//	batch export-all [-workers 4] [-latest]      全部の表を、並行して写す。-latest は、最後の月だけ
//
//	DATABASE_URL         PostgreSQL の接続先
//	BIGQUERY_PROJECT_ID  BigQuery の GCP プロジェクト ID（認証は、実行する環境の既定の認証）
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	bq "cloud.google.com/go/bigquery"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/db"
	"storechat/internal/logging"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/bigquery"
	"storechat/internal/warehouse/postgres"
)

const (
	usageText = `使い方:
  batch export -table 表 -month 年-月
  batch export-all [-workers 並行の数] [-latest]

  -table    写す表（例: sales_daily）
  -month    写す月（例: 2026-09）。店舗・商品・カテゴリの一覧（stores・products・categories）は、月で分けないので付けない
  -workers  同時に流す数（1 以上。省くと 4）
  -latest   最後の月だけ写す（毎日の実行用）。省くと、全期間
`
	defaultWorkers = 4
	rawDataset     = "storechat_raw" // 明細を置くデータセット（ADR-0042）
)

func main() {
	logging.Setup()
	args := os.Args[1:]
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch args[0] {
	case "export":
		task, parseErr := parseExportArgs(args[1:], os.Stderr)
		if parseErr != nil {
			os.Exit(2)
		}
		err = withConnections(ctx, func(source *postgres.Source, destination *bigquery.Destination) error {
			return export(ctx, source, destination, task)
		})
	case "export-all":
		options, parseErr := parseExportAllArgs(args[1:], os.Stderr)
		if parseErr != nil {
			os.Exit(2)
		}
		err = withConnections(ctx, func(source *postgres.Source, destination *bigquery.Destination) error {
			return exportAll(ctx, source, destination, options)
		})
	default:
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}
	if err != nil {
		stop()
		logging.Fatal(err)
	}
}

// exportAllOptions は、export-all の指定。
type exportAllOptions struct {
	Workers    int  // 同時に流す数
	LatestOnly bool // 最後の月だけ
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
	flags := newFlagSet("export")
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
	if table.Whole {
		if *monthText != "" {
			return warehouse.Task{}, fmt.Errorf("%s は月で分けない表です。-month は付けないでください", table.Name)
		}
		return warehouse.Task{Table: table}, nil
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

// parseExportAllArgs は、export-all に続く引数（-workers と -latest）を読む。
// 1 未満・整数でない -workers と、知らない引数は、理由と使い方を usage に書いて、失敗にする。
func parseExportAllArgs(args []string, usage io.Writer) (exportAllOptions, error) {
	options, err := readExportAllArgs(args)
	if err != nil {
		fmt.Fprintf(usage, "エラー: %v\n\n%s", err, usageText)
		return exportAllOptions{}, err
	}
	return options, nil
}

func readExportAllArgs(args []string) (exportAllOptions, error) {
	flags := newFlagSet("export-all")
	workers := flags.Int("workers", defaultWorkers, "")
	latest := flags.Bool("latest", false, "")
	if err := flags.Parse(args); err != nil {
		return exportAllOptions{}, err
	}
	if flags.NArg() > 0 {
		return exportAllOptions{}, fmt.Errorf("知らない引数です: %s", strings.Join(flags.Args(), " "))
	}
	if *workers < 1 {
		return exportAllOptions{}, fmt.Errorf("-workers は 1 以上にしてください（%d）", *workers)
	}
	return exportAllOptions{Workers: *workers, LatestOnly: *latest}, nil
}

func newFlagSet(name string) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard) // 使い方は、こちらで出す
	return flags
}

// withConnections は、DB と BigQuery につないで run を呼び、終わったら閉じる。
// 本物の BigQuery とつなぐ部分は、単体テストを書かない。本番のジョブで確かめる（ADR-0042）。
func withConnections(ctx context.Context, run func(*postgres.Source, *bigquery.Destination) error) error {
	project := os.Getenv("BIGQUERY_PROJECT_ID")
	if project == "" {
		return errors.New("環境変数 BIGQUERY_PROJECT_ID がありません")
	}
	var pool *pgxpool.Pool
	pool, err := db.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	client, err := bq.NewClient(ctx, project)
	if err != nil {
		return fmt.Errorf("BigQuery につなげません: %w", err)
	}
	defer client.Close()
	return run(postgres.NewSource(pool), bigquery.NewDestination(client, rawDataset))
}

// export は、仕事 1 つを写す。
func export(ctx context.Context, source warehouse.Source, destination warehouse.Destination, task warehouse.Task) error {
	started := time.Now()
	rows, err := warehouse.Export(ctx, source, destination, task)
	if err != nil {
		return err
	}
	slog.Info("写しました", "table", task.Table.Name, "month", task.Month.String(), "rows", rows, "seconds", time.Since(started).Seconds())
	return nil
}

// exportAll は、データがある期間の全部の仕事を、並行して写す。終わりに、並行の数・仕事の数・行数・所要時間を残す。
func exportAll(ctx context.Context, source *postgres.Source, destination warehouse.Destination, options exportAllOptions) error {
	started := time.Now()
	tasks, err := warehouse.Plan(ctx, source, warehouse.Tables, options.LatestOnly)
	if err != nil {
		return err
	}
	rows, err := warehouse.ExportAll(ctx, source, destination, tasks, options.Workers)
	if err != nil {
		return err
	}
	slog.Info("すべて写しました",
		"workers", options.Workers, "latest_only", options.LatestOnly, "tasks", len(tasks), "rows", rows,
		"seconds", time.Since(started).Seconds())
	return nil
}
