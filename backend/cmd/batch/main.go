// batch は、日次の集計の入口（docs/adr/0042-warehouse-batch.md・0047-source-databases-cdc.md）。
//
//	batch run        [-workers 4] [-latest]      sync → aggregate → deliver → check の順に流す
//	batch sync       [-workers 4] [-latest]      元の DB の変更を BigQuery に写す（ストリームを再開し、そろったら停止する）
//	batch aggregate  [-workers 4] [-latest]      BigQuery の中で、集計を流す
//	batch deliver    [-workers 4] [-latest]      BigQuery の一覧・日次の表・集計の表を、アプリの DB に配る
//	batch check      [-workers 4] [-latest]      元の DB と BigQuery、明細と集計、BigQuery と DB を、件数と合計で確かめる。違いがあれば失敗
//	batch verify     [-workers 4] [-latest]      DB の集計テーブルを、DB の明細から直接集計した値と突き合わせる。違いがあれば失敗
//	batch local      [-workers 4] [-latest]      手元用。元の DB の表（SOURCE_DATABASE_URL があるとき）か、置き場のフォルダの
//	                                             ファイルを DB に入れ、DB で直接集計する（BigQuery は使わない）
//
//	DATABASE_URL         PostgreSQL の接続先
//	BIGQUERY_PROJECT_ID  BigQuery の GCP プロジェクト ID（認証は、実行する環境の既定の認証。local・verify では使わない）
//	SOURCE_STREAM        変更を写す Datastream のストリーム（projects/…/locations/…/streams/…）。local・verify のほかで使う
//	SOURCE_DATABASE_URL  元の DB の接続先（local・verify のほかで使う。local は、あるときだけ）
//	LANDING_DIR          置き場のフォルダ（local で、SOURCE_DATABASE_URL が無いときに使う）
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

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/db"
	"storechat/internal/logging"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/files"
	"storechat/internal/warehouse/postgres"
)

const (
	usageText = `使い方:
  batch run [-workers 並行の数] [-latest]
  batch sync [-workers 並行の数] [-latest]
  batch aggregate [-workers 並行の数] [-latest]
  batch deliver [-workers 並行の数] [-latest]
  batch check [-workers 並行の数] [-latest]
  batch verify [-workers 並行の数] [-latest]
  batch local [-workers 並行の数] [-latest]

  -workers  同時に流す数（1 以上。省くと 4）
  -latest   最後の月だけ流す（毎日の実行用）。省くと、全期間
  run は sync → aggregate → deliver → check の順に全部流す。sync は元の DB（SOURCE_DATABASE_URL）の変更を、ストリーム（SOURCE_STREAM）で
  BigQuery に写し、aggregate は BigQuery の中で集計し、deliver はアプリの DB に配り、check は件数と合計を確かめる
  verify は、集計テーブルを DB の明細から直接集計した値と突き合わせる（集計の SQL を変えたときに、手で流す）
  local は手元用。元の DB（SOURCE_DATABASE_URL）の表か、それが無ければ置き場（LANDING_DIR）のファイルを DB に入れて、
  DB で直接集計する（BigQuery は使わない）
`
	defaultWorkers = 4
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
	case "run", "sync", "aggregate", "deliver", "check", "verify", "local":
		options, parseErr := parseStageArgs(args[0], args[1:], os.Stderr)
		if parseErr != nil {
			os.Exit(2)
		}
		err = runCommand(ctx, args[0], options)
	default:
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(2)
	}
	if err != nil {
		stop()
		logging.Fatal(err)
	}
}

// runCommand は、命令に要るものにつないで、流す。
func runCommand(ctx context.Context, command string, options runOptions) error {
	switch command {
	case "verify":
		return withDatabase(ctx, func(pool *pgxpool.Pool) error { return verifyStage(ctx, pool, options) })
	case "local":
		if url := os.Getenv("SOURCE_DATABASE_URL"); url != "" {
			return withDatabase(ctx, func(pool *pgxpool.Pool) error {
				source, err := db.Connect(ctx, url)
				if err != nil {
					return fmt.Errorf("元の DB: %w", err)
				}
				defer source.Close()
				return fillFromSource(ctx, pool, source, options)
			})
		}
		dir, err := landingDir(os.Getenv)
		if err != nil {
			return err
		}
		return withDatabase(ctx, func(pool *pgxpool.Pool) error { return fillLocally(ctx, pool, dir, options) })
	case "sync":
		return withSource(ctx, func(c *connections) error { return syncStage(ctx, c.copying, options) })
	case "aggregate":
		return withSource(ctx, func(c *connections) error { return aggregateAll(ctx, c, options) })
	}
	return withSource(ctx, func(c *connections) error {
		return withDatabase(ctx, func(pool *pgxpool.Pool) error {
			switch command {
			case "deliver":
				return deliver(ctx, c, pool, options)
			case "check":
				return checkAll(ctx, c, pool, options)
			}
			return pipeline{
				sync:      func(ctx context.Context) error { return syncStage(ctx, c.copying, options) },
				aggregate: func(ctx context.Context) error { return aggregateAll(ctx, c, options) },
				deliver:   func(ctx context.Context) error { return deliver(ctx, c, pool, options) },
				check:     func(ctx context.Context) error { return checkAll(ctx, c, pool, options) },
			}.run(ctx)
		})
	})
}

// runOptions は、命令の指定。
type runOptions struct {
	Workers    int  // 同時に流す数
	LatestOnly bool // 最後の月だけ
}

// parseStageArgs は、命令に続く引数（-workers と -latest）を読む。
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

// pipeline は、run が順に流す段。
type pipeline struct {
	sync, aggregate, deliver, check func(context.Context) error
}

// run は、写す → 集計する → 配る → 確かめる の順に流す。どこかが失敗したら、次に進まず、その失敗を段の名前つきで返す。
func (p pipeline) run(ctx context.Context) error {
	stages := []struct {
		name string
		do   func(context.Context) error
	}{
		{"写す", p.sync},
		{"集計する", p.aggregate},
		{"配る", p.deliver},
		{"確かめる", p.check},
	}
	for _, stage := range stages {
		if stage.do == nil {
			continue
		}
		if err := stage.do(ctx); err != nil {
			return fmt.Errorf("「%s」の段で失敗しました: %w", stage.name, err)
		}
	}
	return nil
}

// aggregateAll は、BigQuery の中で、集計を並行して流す。月は、元の DB に売上のデータがある月。
func aggregateAll(ctx context.Context, c *connections, options runOptions) error {
	started := time.Now()
	tasks, err := warehouse.PlanAggregates(ctx, c.copying.spans, warehouse.Aggregates, options.LatestOnly)
	if err != nil {
		return err
	}
	if len(tasks) == 0 {
		return errors.New("集計する売上がありません（元の DB に、売上がない）")
	}
	if err := warehouse.AggregateAll(ctx, c.aggregator, tasks, options.Workers); err != nil {
		return err
	}
	slog.Info("集計しました", "workers", options.Workers, "latest_only", options.LatestOnly, "tasks", len(tasks), "seconds", time.Since(started).Seconds())
	return nil
}

// verifyStage は、DB の集計テーブルを、DB の明細から直接集計した値と突き合わせる。
func verifyStage(ctx context.Context, pool *pgxpool.Pool, options runOptions) error {
	started := time.Now()
	tasks, err := warehouse.PlanAggregates(ctx, postgres.NewSource(pool), warehouse.Aggregates, options.LatestOnly)
	if err != nil {
		return err
	}
	if err := verifyAggregates(ctx, postgres.NewVerifier(pool), tasks, options.Workers); err != nil {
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
