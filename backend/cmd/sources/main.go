// sources は、レジ・在庫・会員・気象のシステムの代わりに、生成したデータ（docs/adr/0006-synthetic-data.md）を、
// システムの DB に入れる（docs/adr/0047-source-databases-cdc.md）か、手元のフォルダに明細のファイル（CSV）と
// 送り状にして出す（手元の batch local 用。docs/adr/0046-source-systems.md）。
//
//	sources -database [-systems pos,inventory,members,weather]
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
  sources -database [-systems システム]
  sources -dir フォルダ [-systems システム]

  -database システムの DB に入れる（接続先は、環境変数 SOURCE_DATABASE_URL）
  -dir      出す先の、手元のフォルダ（手元の batch local 用）
  -systems  出すシステム（pos・inventory・members をカンマで区切る。省くと、3 つとも）
`

// options は、sources の指定。
type options struct {
	Dir      string
	Database bool
	Systems  []warehouse.System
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
		return fillDatabase(ctx, opts.Systems)
	}
	started := time.Now()
	slog.Info("データを作って、ファイルを出しています。", "systems", opts.Systems)
	if err := seed.WriteSources(ctx, seed.NewDir(opts.Dir), seed.Generate(seed.Default()), opts.Systems); err != nil {
		return err
	}
	slog.Info("ファイルと送り状を出しました。", "took", time.Since(started).Round(time.Second).String())
	return nil
}

// fillDatabase は、データを作って、システムの DB に入れる。
func fillDatabase(ctx context.Context, systems []warehouse.System) error {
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
	slog.Info("データを作って、システムの DB に入れています。", "systems", systems)
	if err := seed.WriteDatabase(ctx, pool, seed.Generate(seed.Default()), systems); err != nil {
		return err
	}
	slog.Info("システムの DB に入れました。", "took", time.Since(started).Round(time.Second).String())
	return nil
}
