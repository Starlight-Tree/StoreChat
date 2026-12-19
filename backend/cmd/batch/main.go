// batch は、日次の集計の入口（docs/adr/0042-warehouse-batch.md）。
//
//	batch export -table 表 -month 年-月         DB の表の 1 か月分を、BigQuery に写す（一覧の表は、-month なしで丸ごと）
//	batch export-all [-workers 4] [-latest]      全部の表を、並行して写す。-latest は、最後の月だけ
//	batch aggregate  [-workers 4] [-latest]      BigQuery の中で、集計を流す
//	batch write-back [-workers 4] [-latest]      集計の結果を、DB の集計テーブルに戻す（読むのは並行、書くのは 1 本）
//	batch verify     [-workers 4] [-latest]      DB の集計テーブルを、明細から直接集計した値と突き合わせる。違いがあれば失敗
//	batch run        [-workers 4] [-latest]      export-all → aggregate → write-back → verify の順に流す
//	batch local      [-workers 4] [-latest]      手元用。置き場のフォルダのファイルを DB に入れ、DB で直接集計する（BigQuery は使わない）
//	batch load -table 表 -month 年-月            置き場のファイル 1 つを、BigQuery に載せる（一覧の表は、-month なし）
//	batch load-all   [-workers 4] [-latest]      置き場の全部の表を、BigQuery に載せる
//	batch deliver    [-workers 4] [-latest]      BigQuery の一覧・日次の表・集計の表を、アプリの DB に配る
//	batch check      [-workers 4] [-latest]      送り状と BigQuery、明細と集計、BigQuery と DB を、件数と合計で確かめる。違いがあれば失敗
//
//	DATABASE_URL         PostgreSQL の接続先
//	BIGQUERY_PROJECT_ID  BigQuery の GCP プロジェクト ID（認証は、実行する環境の既定の認証。local では使わない）
//	LANDING_BUCKET       置き場の Cloud Storage のバケット（load・load-all・deliver・check で使う）
//	LANDING_DIR          置き場のフォルダ（local で使う）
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
	"storechat/internal/warehouse/files"
	"storechat/internal/warehouse/postgres"
)

const (
	usageText = `使い方:
  batch export -table 表 -month 年-月
  batch export-all [-workers 並行の数] [-latest]
  batch aggregate [-workers 並行の数] [-latest]
  batch write-back [-workers 並行の数] [-latest]
  batch verify [-workers 並行の数] [-latest]
  batch run [-workers 並行の数] [-latest]
  batch local [-workers 並行の数] [-latest]
  batch load -table 表 -month 年-月
  batch load-all [-workers 並行の数] [-latest]
  batch deliver [-workers 並行の数] [-latest]
  batch check [-workers 並行の数] [-latest]

  -table   写す表（例: sales_daily）
  -month    写す月（例: 2026-09）。一覧（stores・products・categories・regions・members）は、月で分けないので付けない
  -workers  同時に流す数（1 以上。省くと 4）
  -latest   最後の月だけ流す（毎日の実行用）。省くと、全期間
  aggregate は BigQuery の中で集計し、write-back は結果を DB に戻し、verify は DB の集計を明細と突き合わせる。run は、この順に全部流す
  local は手元用。置き場（LANDING_DIR）のファイルを DB に入れ、DB で直接集計して、集計テーブルに入れる（BigQuery は使わない）
  load と load-all は置き場（LANDING_BUCKET）のファイルを BigQuery に載せ、deliver は BigQuery からアプリの DB に配り、check は件数と合計を確かめる
`
	defaultWorkers = 4
	rawDataset     = "storechat_raw"  // 明細を置くデータセット（ADR-0042）
	martDataset    = "storechat_mart" // 集計を置くデータセット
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
		err = withConnections(ctx, func(c *connections) error {
			return export(ctx, c.source, c.destination, task)
		})
	case "export-all":
		options, parseErr := parseExportAllArgs(args[1:], os.Stderr)
		if parseErr != nil {
			os.Exit(2)
		}
		err = withConnections(ctx, func(c *connections) error {
			return exportAll(ctx, c.source, c.destination, options)
		})
	case "aggregate", "write-back", "verify", "run":
		options, parseErr := parseStageArgs(args[0], args[1:], os.Stderr)
		if parseErr != nil {
			os.Exit(2)
		}
		err = withConnections(ctx, func(c *connections) error {
			return runStage(ctx, args[0], c, options)
		})
	case "load":
		task, parseErr := parseLoadArgs(args[1:], os.Stderr)
		if parseErr != nil {
			os.Exit(2)
		}
		err = withLanding(ctx, func(c *landingConnections) error {
			return load(ctx, c, []warehouse.Task{task}, 1)
		})
	case "load-all":
		options, parseErr := parseStageArgs(args[0], args[1:], os.Stderr)
		if parseErr != nil {
			os.Exit(2)
		}
		err = withLanding(ctx, func(c *landingConnections) error {
			return loadAll(ctx, c, options)
		})
	case "deliver", "check":
		options, parseErr := parseStageArgs(args[0], args[1:], os.Stderr)
		if parseErr != nil {
			os.Exit(2)
		}
		err = withLanding(ctx, func(c *landingConnections) error {
			return withDatabase(ctx, func(pool *pgxpool.Pool) error {
				if args[0] == "check" {
					return checkAll(ctx, c, pool, options)
				}
				return deliver(ctx, c, pool, options)
			})
		})
	case "local":
		options, parseErr := parseStageArgs(args[0], args[1:], os.Stderr)
		if parseErr != nil {
			os.Exit(2)
		}
		var dir string
		if dir, err = landingDir(os.Getenv); err == nil {
			err = withDatabase(ctx, func(pool *pgxpool.Pool) error {
				return fillLocally(ctx, pool, dir, options)
			})
		}
	default:
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}
	if err != nil {
		stop()
		logging.Fatal(err)
	}
}

// runOptions は、export-all・aggregate・write-back・verify・run の指定。
type runOptions struct {
	Workers    int  // 同時に流す数
	LatestOnly bool // 最後の月だけ
}

// parseExportArgs は、export に続く引数（-table と -month）を読む。
// 足りないとき、知らない表、月でない文字は、理由と使い方を usage に書いて、失敗にする。
func parseExportArgs(args []string, usage io.Writer) (warehouse.Task, error) {
	task, err := readTableArgs("export", args)
	if err != nil {
		fmt.Fprintf(usage, "エラー: %v\n\n%s", err, usageText)
		return warehouse.Task{}, err
	}
	return task, nil
}

// readTableArgs は、1 つの表を指定する引数（-table と -month）を読む。
func readTableArgs(command string, args []string) (warehouse.Task, error) {
	flags := newFlagSet(command)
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
func parseExportAllArgs(args []string, usage io.Writer) (runOptions, error) {
	options, err := readExportAllArgs(args)
	if err != nil {
		fmt.Fprintf(usage, "エラー: %v\n\n%s", err, usageText)
		return runOptions{}, err
	}
	return options, nil
}

func readExportAllArgs(args []string) (runOptions, error) {
	return readRunArgs("export-all", args)
}

// parseStageArgs は、aggregate・write-back・verify・run に続く引数（-workers と -latest）を読む。
// 1 未満・整数でない -workers と、知らない引数は、理由と使い方を usage に書いて、失敗にする。
func parseStageArgs(command string, args []string, usage io.Writer) (runOptions, error) {
	options, err := readRunArgs(command, args)
	if err != nil {
		fmt.Fprintf(usage, "エラー: %v\n\n%s", err, usageText)
		return runOptions{}, err
	}
	return options, nil
}

func readRunArgs(command string, args []string) (runOptions, error) {
	flags := newFlagSet(command)
	workers := flags.Int("workers", defaultWorkers, "")
	latest := flags.Bool("latest", false, "")
	if err := flags.Parse(args); err != nil {
		return runOptions{}, err
	}
	if flags.NArg() > 0 {
		return runOptions{}, fmt.Errorf("知らない引数です: %s", strings.Join(flags.Args(), " "))
	}
	if *workers < 1 {
		return runOptions{}, fmt.Errorf("-workers は 1 以上にしてください（%d）", *workers)
	}
	return runOptions{Workers: *workers, LatestOnly: *latest}, nil
}

func newFlagSet(name string) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard) // 使い方は、こちらで出す
	return flags
}

// connections は、DB と BigQuery への、つなぎ。
type connections struct {
	source      *postgres.Source
	destination *bigquery.Destination
	aggregator  *bigquery.Aggregator
	aggregates  *postgres.Aggregates
	verifier    *postgres.Verifier
}

// withConnections は、DB と BigQuery につないで run を呼び、終わったら閉じる。
// 本物の BigQuery とつなぐ部分は、単体テストを書かない。本番のジョブで確かめる（ADR-0042）。
func withConnections(ctx context.Context, run func(*connections) error) error {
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
	return run(&connections{
		source:      postgres.NewSource(pool),
		destination: bigquery.NewDestination(client, rawDataset),
		aggregator:  bigquery.NewAggregator(client, rawDataset, martDataset),
		aggregates:  postgres.NewAggregates(pool),
		verifier:    postgres.NewVerifier(pool),
	})
}

// withDatabase は、DB だけにつないで run を呼び、終わったら閉じる（local 用。BigQuery にはつながない）。
func withDatabase(ctx context.Context, run func(*pgxpool.Pool) error) error {
	pool, err := db.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	return run(pool)
}

// landingDir は、手元の置き場のフォルダを、LANDING_DIR から受け取る。
func landingDir(getenv func(string) string) (string, error) {
	dir := getenv("LANDING_DIR")
	if dir == "" {
		return "", errors.New("環境変数 LANDING_DIR がありません（sources -dir で出したフォルダ）")
	}
	return dir, nil
}

// fillLocally は、手元用に、置き場のフォルダ（dir）のファイルを、DB の一覧と日次の表に入れ、DB で直接集計した値を
// 集計テーブルに入れる。入れた表 × 月の件数と合計は、送り状と比べる。BigQuery は使わない（docs/adr/0046-source-systems.md）。
func fillLocally(ctx context.Context, pool *pgxpool.Pool, dir string, options runOptions) error {
	started := time.Now()
	landing := files.NewLanding(dir)
	tasks, aggregates, err := planDelivery(ctx, landing, options.LatestOnly)
	if err != nil {
		return err
	}
	rows, err := warehouse.Deliver(ctx, landing, postgres.NewWriter(pool), tasks, postgres.NewDirect(pool), postgres.NewAggregates(pool), aggregates, options.Workers)
	if err != nil {
		return err
	}
	differences, err := warehouse.CheckLoaded(ctx, landing, "DB", postgres.NewTotals(pool), tasks, options.Workers)
	if err != nil {
		return err
	}
	if err := differenceError(checkResult{"送り状と DB", differences}); err != nil {
		return err
	}
	slog.Info("置き場のファイルを DB に入れて、直接集計しました", "workers", options.Workers, "latest_only", options.LatestOnly,
		"tasks", len(tasks)+len(aggregates), "rows", rows, "seconds", time.Since(started).Seconds())
	return nil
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
func exportAll(ctx context.Context, source *postgres.Source, destination warehouse.Destination, options runOptions) error {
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

// pipeline は、run が順に流す 4 つの段。
type pipeline struct {
	export, aggregate, writeBack, verify func(context.Context) error
}

// run は、写す → 集計する → 戻す → 突き合わせ の順に流す。どこかが失敗したら、次に進まず、その失敗を段の名前つきで返す。
func (p pipeline) run(ctx context.Context) error {
	stages := []struct {
		name string
		do   func(context.Context) error
	}{
		{"写す", p.export},
		{"集計する", p.aggregate},
		{"戻す", p.writeBack},
		{"突き合わせ", p.verify},
	}
	for _, stage := range stages {
		if err := stage.do(ctx); err != nil {
			return fmt.Errorf("「%s」の段で失敗しました: %w", stage.name, err)
		}
	}
	return nil
}

// runStage は、aggregate・write-back・verify・run のどれかを流す。
func runStage(ctx context.Context, command string, c *connections, options runOptions) error {
	aggregate := func(ctx context.Context) error { return aggregateAll(ctx, c, options) }
	writeBack := func(ctx context.Context) error { return writeBackAll(ctx, c, options) }
	verify := func(ctx context.Context) error { return verifyStage(ctx, c, options) }
	switch command {
	case "aggregate":
		return aggregate(ctx)
	case "write-back":
		return writeBack(ctx)
	case "verify":
		return verify(ctx)
	default:
		return pipeline{
			export:    func(ctx context.Context) error { return exportAll(ctx, c.source, c.destination, options) },
			aggregate: aggregate,
			writeBack: writeBack,
			verify:    verify,
		}.run(ctx)
	}
}

// aggregateTasks は、集計を流す仕事（集計 × 月）を作る。
func aggregateTasks(ctx context.Context, c *connections, options runOptions) ([]warehouse.AggregateTask, error) {
	return warehouse.PlanAggregates(ctx, c.source, warehouse.Aggregates, options.LatestOnly)
}

// aggregateAll は、BigQuery の中で、集計を並行して流す。
func aggregateAll(ctx context.Context, c *connections, options runOptions) error {
	started := time.Now()
	tasks, err := aggregateTasks(ctx, c, options)
	if err != nil {
		return err
	}
	if err := warehouse.AggregateAll(ctx, c.aggregator, tasks, options.Workers); err != nil {
		return err
	}
	slog.Info("集計しました", "workers", options.Workers, "latest_only", options.LatestOnly, "tasks", len(tasks), "seconds", time.Since(started).Seconds())
	return nil
}

// writeBackAll は、集計の結果を、DB の集計テーブルに戻す。
func writeBackAll(ctx context.Context, c *connections, options runOptions) error {
	started := time.Now()
	tasks, err := aggregateTasks(ctx, c, options)
	if err != nil {
		return err
	}
	rows, err := warehouse.WriteBackAll(ctx, c.aggregator, c.aggregates, tasks, options.Workers)
	if err != nil {
		return err
	}
	slog.Info("DB に戻しました", "workers", options.Workers, "latest_only", options.LatestOnly, "tasks", len(tasks), "rows", rows, "seconds", time.Since(started).Seconds())
	return nil
}

// verifyStage は、DB の集計テーブルを、明細から直接集計した値と突き合わせる。
func verifyStage(ctx context.Context, c *connections, options runOptions) error {
	started := time.Now()
	tasks, err := aggregateTasks(ctx, c, options)
	if err != nil {
		return err
	}
	if err := verifyAggregates(ctx, c.verifier, tasks, options.Workers); err != nil {
		return err
	}
	slog.Info("突き合わせました。違いはありません", "workers", options.Workers, "tasks", len(tasks), "seconds", time.Since(started).Seconds())
	return nil
}

// verifyAggregates は、tasks の集計と月を突き合わせ、違いが 1 つでもあれば、集計・月・違う行の数を挙げて失敗にする。
func verifyAggregates(ctx context.Context, verifier warehouse.Verifier, tasks []warehouse.AggregateTask, workers int) error {
	differences, err := warehouse.VerifyAll(ctx, verifier, tasks, workers)
	if err != nil {
		return err
	}
	if len(differences) == 0 {
		return nil
	}
	lines := make([]string, len(differences))
	for i, d := range differences {
		lines[i] = fmt.Sprintf("%s %s: %d 行", d.Aggregate.Name, d.Month, d.Rows)
	}
	return fmt.Errorf("DB の集計テーブルが、明細から直接集計した値と違います（%s）", strings.Join(lines, "、"))
}
