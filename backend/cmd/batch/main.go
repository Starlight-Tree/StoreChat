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
// 毎日の実行は run -latest -lookback 1（最後の月と、その前の月）。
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
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/db"
	"storechat/internal/logging"
	"storechat/internal/warehouse"
)

const (
	usageText = `使い方:
  batch run [-workers 並行の数] [-latest [-lookback 月の数]]
  batch sync [-workers 並行の数] [-latest [-lookback 月の数]]
  batch aggregate [-workers 並行の数] [-latest [-lookback 月の数]]
  batch deliver [-workers 並行の数] [-latest [-lookback 月の数]]
  batch check [-workers 並行の数] [-latest [-lookback 月の数]]
  batch verify [-workers 並行の数] [-latest [-lookback 月の数]]
  batch local [-workers 並行の数] [-latest]

  -workers  同時に流す数（1 以上。省くと 4）
  -latest   最後の月だけ流す。省くと、全期間
  -lookback  -latest のとき、その前の月も、この数だけ流す（遅れて届いたデータを拾う。毎日の実行は 1。省くと 0）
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
	Lookback   int  // LatestOnly のとき、その前に流す月の数
}

// within は、流す期間を spans に当てはめる。返す bool は、最後の月だけに絞るか（前の月も流すときは、spans の方で絞る）。
func (o runOptions) within(spans warehouse.Spanner) (warehouse.Spanner, bool) {
	if o.LatestOnly && o.Lookback > 0 {
		return warehouse.Lookback(spans, o.Lookback), false
	}
	return spans, o.LatestOnly
}

// parseStageArgs は、命令に続く引数（-workers・-latest・-lookback）を読む。
// 1 未満・整数でない -workers と、使えない -lookback と、知らない引数は、理由と使い方を usage に書いて、失敗にする。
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
	lookback := flags.Int("lookback", 0, "")
	if err := flags.Parse(args); err != nil {
		return runOptions{}, err
	}
	if flags.NArg() > 0 {
		return runOptions{}, fmt.Errorf("知らない引数です: %s", strings.Join(flags.Args(), " "))
	}
	if *workers < 1 {
		return runOptions{}, fmt.Errorf("-workers は 1 以上にしてください（%d）", *workers)
	}
	if *lookback < 0 {
		return runOptions{}, fmt.Errorf("-lookback は 0 以上にしてください（%d）", *lookback)
	}
	if *lookback > 0 && (!*latest || command == "local") {
		return runOptions{}, errors.New("-lookback は、-latest と一緒に使います（local では使えません）")
	}
	return runOptions{Workers: *workers, LatestOnly: *latest, Lookback: *lookback}, nil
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
