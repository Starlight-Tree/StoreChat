// sources は、レジ・在庫・会員のシステムの代わりに、生成したデータ（docs/adr/0006-synthetic-data.md）を、
// 明細のファイル（CSV）と送り状にして出す（docs/adr/0046-source-systems.md）か、システムの DB に入れる
// （docs/adr/0047-source-databases-cdc.md）。
//
//	sources -dir フォルダ [-systems pos,inventory,members]
//	sources -bucket バケット [-prefix フォルダ] [-systems pos,inventory,members]
//	sources -database [-systems pos,inventory,members]
//
//	SOURCE_DATABASE_URL  システムの DB の接続先（-database で使う）
//
// -bucket の認証は、実行する環境の既定の認証を使う。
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

	"cloud.google.com/go/storage"

	"storechat/internal/db"
	"storechat/internal/logging"
	"storechat/internal/seed"
	"storechat/internal/warehouse"
)

const usageText = `使い方:
  sources -dir フォルダ [-systems システム]
  sources -bucket バケット [-prefix フォルダ] [-systems システム]
  sources -database [-systems システム]

  -dir      出す先の、手元のフォルダ
  -bucket   出す先の、Cloud Storage のバケット
  -prefix   バケットの中のフォルダ（省くと、バケットの直下）
  -database システムの DB に入れる（接続先は、環境変数 SOURCE_DATABASE_URL）
  -systems  出すシステム（pos・inventory・members をカンマで区切る。省くと、3 つとも）
`

// options は、sources の指定。
type options struct {
	Dir, Bucket, Prefix string
	Database            bool
	Systems             []warehouse.System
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
	flags.StringVar(&opts.Bucket, "bucket", "", "")
	flags.StringVar(&opts.Prefix, "prefix", "", "")
	flags.BoolVar(&opts.Database, "database", false, "")
	names := flags.String("systems", "pos,inventory,members", "")
	if err := flags.Parse(args); err != nil {
		return options{}, err
	}
	if flags.NArg() > 0 {
		return options{}, fmt.Errorf("知らない引数です: %s", strings.Join(flags.Args(), " "))
	}
	targets := 0
	for _, chosen := range []bool{opts.Dir != "", opts.Bucket != "", opts.Database} {
		if chosen {
			targets++
		}
	}
	if targets != 1 {
		return options{}, errors.New("出す先は、-dir・-bucket・-database の、どれか 1 つを指定してください")
	}
	if opts.Prefix != "" && opts.Bucket == "" {
		return options{}, errors.New("-prefix は、-bucket と一緒に指定してください")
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
	var store seed.FileStore = seed.NewDir(opts.Dir)
	if opts.Bucket != "" {
		client, err := storage.NewClient(ctx)
		if err != nil {
			return fmt.Errorf("Cloud Storage に接続できません: %w", err)
		}
		defer client.Close()
		store = seed.NewBucket(client, opts.Bucket, opts.Prefix)
	}

	started := time.Now()
	slog.Info("データを作って、ファイルを出しています。", "systems", opts.Systems)
	if err := seed.WriteSources(ctx, store, seed.Generate(seed.Default()), opts.Systems); err != nil {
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
