// sources は、レジ・在庫・会員・気象のシステムの代わりに、生成したデータ（docs/adr/0006-synthetic-data.md）を、
// システムの DB に入れる（docs/adr/0047-source-databases-cdc.md）か、手元のフォルダに明細のファイル（CSV）と
// 送り状にして出す（手元の batch local 用。docs/adr/0046-source-systems.md）。
// -daily は、システムの DB にある最後の日の次の日から、前の日までの分を足す（毎日の実行。docs/adr/0090-daily-synthetic-data.md）。
//
//	sources -database [-reset] [-systems pos,inventory,members,weather]
//	sources -database -daily [-until 日付]
//	sources -dir フォルダ [-systems pos,inventory,members,weather]
//
//	SOURCE_DATABASE_URL  システムの DB の接続先（-database で使う）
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
	"slices"
	"strings"
	"syscall"
	"time"

	"storechat/internal/db"
	"storechat/internal/logging"
	"storechat/internal/seed"
	"storechat/internal/warehouse"
)

const usageText = `使い方:
  sources -database [-reset] [-systems システム]
  sources -database -daily [-until 日付]
  sources -dir フォルダ [-systems システム]

  -database システムの DB に入れる（接続先は、環境変数 SOURCE_DATABASE_URL）
  -dir      出す先の、手元のフォルダ（手元の batch local 用）
  -reset    足した日の行（固定のデータより後の日）を消して、入れ直す。付けなければ、足した日があるときは断る
  -daily    入れ直さずに、最後の日の次の日から、前の日（日本時間）までの分を足す。全部のシステムに足す
  -until    足す最後の日（2026-12-29 の形。手元で試すとき用。省くと、前の日）
  -systems  出すシステム（pos・inventory・members をカンマで区切る。省くと、3 つとも）
`

// options は、sources の指定。
type options struct {
	Dir      string
	Database bool
	Systems  []warehouse.System
	Reset    bool      // 足した日の行を消して、入れ直す
	Daily    bool      // 入れ直さずに、続きの日を足す
	Until    time.Time // 足す最後の日。ゼロなら、前の日
}

func main() {
	logging.Setup()
	opts, err := parseArgs(os.Args[1:], os.Stderr)
	if err != nil {
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, opts); err != nil {
		stop()
		logging.Fatal(err)
	}
}

// parseArgs は、引数を読む。出す先が両方ある・どちらも無いとき、知らないシステム、知らない引数は、
// 理由と使い方を usage に書いて、失敗にする。
func parseArgs(args []string, usage io.Writer) (options, error) {
	opts, err := readArgs(args)
	if err != nil {
		fmt.Fprintf(usage, "エラー: %v\n\n%s", err, usageText)
		return options{}, err
	}
	return opts, nil
}

func readArgs(args []string) (options, error) {
	flags := flag.NewFlagSet("sources", flag.ContinueOnError)
	flags.SetOutput(io.Discard) // 使い方は、こちらで出す
	var opts options
	flags.StringVar(&opts.Dir, "dir", "", "")
	flags.BoolVar(&opts.Database, "database", false, "")
	flags.BoolVar(&opts.Reset, "reset", false, "")
	flags.BoolVar(&opts.Daily, "daily", false, "")
	until := flags.String("until", "", "")
	names := flags.String("systems", "pos,inventory,members,weather", "")
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	if flags.NArg() > 0 {
		return options{}, fmt.Errorf("知らない引数です: %s", strings.Join(flags.Args(), " "))
	}
	if (opts.Dir != "") == opts.Database {
		return options{}, errors.New("出す先は、-dir・-database の、どちらか 1 つを指定してください")
	}
	systemsGiven := false
	flags.Visit(func(f *flag.Flag) { systemsGiven = systemsGiven || f.Name == "systems" })
	switch {
	case (opts.Daily || opts.Reset) && !opts.Database:
		return options{}, errors.New("-daily・-reset は、-database と一緒に使います")
	case opts.Daily && (opts.Reset || systemsGiven):
		return options{}, errors.New("-daily は、-reset・-systems と一緒に使えません（全部のシステムに、続きの日を足します）")
	case *until != "" && !opts.Daily:
		return options{}, errors.New("-until は、-daily と一緒に使います")
	}
	if *until != "" {
		day, err := time.Parse(time.DateOnly, *until)
		if err != nil {
			return options{}, fmt.Errorf("-until は 2026-12-29 の形にしてください（%s）", *until)
		}
		opts.Until = day
	}
	for name := range strings.SplitSeq(*names, ",") {
		system := warehouse.System(name)
		if !slices.Contains(warehouse.Systems, system) {
			return options{}, fmt.Errorf("知らないシステムです: %q（pos・inventory・members）", name)
		}
		opts.Systems = append(opts.Systems, system)
	}
	return opts, nil
}

// run は、データを作って、指定の先に出す。
func run(ctx context.Context, opts options) error {
	if opts.Database {
		return fillDatabase(ctx, opts)
	}
	started := time.Now()
	slog.Info("データを作って、ファイルを出しています。", "systems", opts.Systems)
	if err := seed.WriteSources(ctx, seed.NewDir(opts.Dir), seed.Generate(seed.Default()), opts.Systems); err != nil {
		return err
	}
	slog.Info("ファイルと送り状を出しました。", "took", time.Since(started).Round(time.Second).String())
	return nil
}

var japan = time.FixedZone("JST", 9*60*60)

// yesterday は、now の前の日（日本の日付）。
func yesterday(now time.Time) time.Time {
	year, month, day := now.In(japan).Date()
	return time.Date(year, month, day-1, 0, 0, 0, 0, time.UTC)
}

// fillDatabase は、データを作って、システムの DB に入れるか、続きの日を足す。
func fillDatabase(ctx context.Context, opts options) error {
	url := os.Getenv("SOURCE_DATABASE_URL")
	if url == "" {
		return errors.New("環境変数 SOURCE_DATABASE_URL がありません")
	}
	pool, err := db.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer pool.Close()

	started := time.Now()
	if opts.Daily {
		until := opts.Until
		if until.IsZero() {
			until = yesterday(started)
		}
		added, err := seed.ExtendDatabase(ctx, pool, seed.Default(), until)
		if err != nil {
			return err
		}
		slog.Info("システムの DB に、続きの日を足しました。", "until", until.Format(time.DateOnly), "days", added, "took", time.Since(started).Round(time.Second).String())
		return nil
	}
	slog.Info("データを作って、システムの DB に入れています。", "systems", opts.Systems)
	if err := seed.RefillDatabase(ctx, pool, seed.Generate(seed.Default()), opts.Systems, opts.Reset); err != nil {
		return err
	}
	slog.Info("システムの DB に入れました。", "took", time.Since(started).Round(time.Second).String())
	return nil
}
