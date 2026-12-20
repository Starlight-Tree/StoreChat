package main

// 置き場のファイルから始める段（docs/adr/0046-source-systems.md）。載せる・配る・確かめる。
// 配る・確かめるは、元の DB の写し（copy.go）でも使う。

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"
	"time"

	bq "cloud.google.com/go/bigquery"
	"cloud.google.com/go/storage"
	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
	"storechat/internal/warehouse/bigquery"
	"storechat/internal/warehouse/gcs"
	"storechat/internal/warehouse/postgres"
)

// parseLoadArgs は、load に続く引数（-table と -month）を読む。読み方と断り方は export と同じ。
func parseLoadArgs(args []string, usage io.Writer) (warehouse.Task, error) {
	task, err := readTableArgs("load", args)
	if err != nil {
		fmt.Fprintf(usage, "エラー: %v\n\n%s", err, usageText)
		return warehouse.Task{}, err
	}
	return task, nil
}

// landingBucket は、置き場のバケットの名前を、LANDING_BUCKET から受け取る。
func landingBucket(getenv func(string) string) (string, error) {
	bucket := getenv("LANDING_BUCKET")
	if bucket == "" {
		return "", errors.New("環境変数 LANDING_BUCKET がありません")
	}
	return bucket, nil
}

// landingConnections は、置き場（か元の DB）と BigQuery への、つなぎ。
type landingConnections struct {
	getenv     func(string) string
	files      warehouse.LandingWriter // レジから受け取ったファイルを置く先
	landing    warehouse.Landing
	loader     *bigquery.Loader
	checker    *bigquery.Checker
	detail     warehouse.Source // 配る明細を、BigQuery から読む
	aggregator *bigquery.Aggregator
	copying    *copyConnections // 元の DB の写し（SOURCE_STREAM があるとき）。無ければ nil で、置き場のファイルから始める
}

// spans は、集計の月を決める元。
func (c *landingConnections) spans() warehouse.Spanner {
	if c.copying != nil {
		return c.copying.spans
	}
	return warehouse.LandingSpans(c.landing)
}

// plan は、配る・確かめる仕事を作る。
func (c *landingConnections) plan(ctx context.Context, latestOnly bool) ([]warehouse.Task, []warehouse.AggregateTask, error) {
	if c.copying != nil {
		return planCopied(ctx, c.copying.spans, latestOnly)
	}
	return planDelivery(ctx, c.landing, latestOnly)
}

// withLanding は、置き場（Cloud Storage）と BigQuery につないで run を呼び、終わったら閉じる。
// SOURCE_STREAM があるときは、置き場の代わりに、元の DB とストリームにつなぐ。
// 本物につなぐ部分は、単体テストを書かない。本番のジョブで確かめる。
func withLanding(ctx context.Context, run func(*landingConnections) error) error {
	project := os.Getenv("BIGQUERY_PROJECT_ID")
	if project == "" {
		return errors.New("環境変数 BIGQUERY_PROJECT_ID がありません")
	}
	if stream := sourceStream(os.Getenv); stream != "" {
		return withSource(ctx, project, stream, run)
	}
	bucket, err := landingBucket(os.Getenv)
	if err != nil {
		return err
	}
	files, err := storage.NewClient(ctx)
	if err != nil {
		return fmt.Errorf("Cloud Storage につなげません: %w", err)
	}
	defer files.Close()
	client, err := bq.NewClient(ctx, project)
	if err != nil {
		return fmt.Errorf("BigQuery につなげません: %w", err)
	}
	defer client.Close()
	landing := gcs.NewLanding(files, bucket)
	return run(&landingConnections{
		getenv:     os.Getenv,
		files:      landing,
		landing:    landing,
		loader:     bigquery.NewLoader(client),
		checker:    bigquery.NewChecker(client, martDataset),
		detail:     bigquery.NewDetail(client),
		aggregator: bigquery.NewAggregator(client, martDataset),
	})
}

// load は、指定の仕事を載せる。
func load(ctx context.Context, c *landingConnections, tasks []warehouse.Task, workers int) error {
	started := time.Now()
	rows, err := warehouse.LoadAll(ctx, c.landing, c.loader, tasks, workers)
	if err != nil {
		return err
	}
	slog.Info("載せました", "workers", workers, "tasks", len(tasks), "rows", rows, "seconds", time.Since(started).Seconds())
	return nil
}

// loadAll は、置き場の全部の表を、並行して載せる。
func loadAll(ctx context.Context, c *landingConnections, options runOptions) error {
	tasks, err := planLoads(ctx, c.landing, options.LatestOnly)
	if err != nil {
		return err
	}
	return load(ctx, c, tasks, options.Workers)
}

// planLoads は、置き場にあるファイルから、載せる仕事を作る。ファイルが 1 つも無ければ、失敗にする
// （何も載せず・何も確かめないまま、成功にしないため）。
func planLoads(ctx context.Context, landing warehouse.Landing, latestOnly bool) ([]warehouse.Task, error) {
	tasks, err := warehouse.PlanLoads(ctx, landing, warehouse.Tables, latestOnly)
	if err != nil {
		return nil, err
	}
	if len(tasks) == 0 {
		return nil, errors.New("置き場に、ファイルがありません")
	}
	return tasks, nil
}

// deliver は、BigQuery の一覧・日次の表・集計の表を、アプリの DB に配る。
func deliver(ctx context.Context, c *landingConnections, pool *pgxpool.Pool, options runOptions) error {
	started := time.Now()
	tasks, aggregates, err := c.plan(ctx, options.LatestOnly)
	if err != nil {
		return err
	}
	rows, err := warehouse.Deliver(ctx, c.detail, postgres.NewWriter(pool), tasks, c.aggregator, postgres.NewAggregates(pool), aggregates, options.Workers)
	if err != nil {
		return err
	}
	slog.Info("アプリの DB に配りました", "workers", options.Workers, "latest_only", options.LatestOnly,
		"tasks", len(tasks)+len(aggregates), "rows", rows, "seconds", time.Since(started).Seconds())
	return nil
}

// planDelivery は、置き場にあるファイルから、表の仕事と、集計の仕事を作る。
func planDelivery(ctx context.Context, landing warehouse.Landing, latestOnly bool) ([]warehouse.Task, []warehouse.AggregateTask, error) {
	tasks, err := planLoads(ctx, landing, latestOnly)
	if err != nil {
		return nil, nil, err
	}
	aggregates, err := warehouse.PlanAggregates(ctx, warehouse.LandingSpans(landing), warehouse.Aggregates, latestOnly)
	if err != nil {
		return nil, nil, err
	}
	return tasks, aggregates, nil
}

// checkAll は、受け取り（送り状と BigQuery。元の DB の写しでは、元の DB と BigQuery）・集計（明細と集計の表）・配り（BigQuery とアプリの DB）を確かめ、
// 違いがあれば失敗にする。
func checkAll(ctx context.Context, c *landingConnections, pool *pgxpool.Pool, options runOptions) error {
	started := time.Now()
	tasks, aggregateTasks, err := c.plan(ctx, options.LatestOnly)
	if err != nil {
		return err
	}
	received := checkResult{name: "受け取り（送り状と BigQuery）"}
	if c.copying != nil {
		received.name = "写し（元の DB と BigQuery）"
		received.differences, err = warehouse.CheckCopied(ctx, c.copying.source, c.copying.copied, tasks, options.Workers)
	} else {
		received.differences, err = warehouse.CheckReceived(ctx, c.landing, c.checker, tasks, options.Workers)
	}
	if err != nil {
		return err
	}
	aggregated, err := warehouse.CheckAggregates(ctx, c.checker, aggregateTasks, options.Workers)
	if err != nil {
		return err
	}
	delivered, err := warehouse.CheckDelivered(ctx, c.checker, postgres.NewTotals(pool), tasks, aggregateTasks, options.Workers)
	if err != nil {
		return err
	}
	if err := differenceError(
		received,
		checkResult{"集計（明細と集計の表）", aggregated},
		checkResult{"配り（BigQuery とアプリの DB）", delivered},
	); err != nil {
		return err
	}
	slog.Info("確かめました。違いはありません", "workers", options.Workers, "tasks", len(tasks)+len(aggregateTasks), "seconds", time.Since(started).Seconds())
	return nil
}

// checkResult は、1 つの確認の名前と、見つかった違い。
type checkResult struct {
	name        string
	differences []warehouse.TableDifference
}

// differenceError は、確認の違いを、確認の名前ごとに並べたエラーにする。違いが無ければ nil。
func differenceError(results ...checkResult) error {
	var lines []string
	for _, group := range results {
		for _, d := range group.differences {
			lines = append(lines, fmt.Sprintf("%s %s: %s", group.name, d.Label, strings.Join(d.Items, "、")))
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return fmt.Errorf("確認で違いがありました（%s）", strings.Join(lines, " / "))
}
