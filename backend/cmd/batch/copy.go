package main

// 元の DB の変更を BigQuery に写す形の段（docs/adr/0047-source-databases-cdc.md）。

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	bq "cloud.google.com/go/bigquery"
	"github.com/jackc/pgx/v5/pgxpool"
	api "google.golang.org/api/datastream/v1"

	"storechat/internal/db"
	"storechat/internal/warehouse"
	"storechat/internal/warehouse/bigquery"
	"storechat/internal/warehouse/datastream"
	"storechat/internal/warehouse/postgres"
)

const (
	copiedBytesBilled = 1 << 30          // 写した表の問い合わせ 1 本が読んでよい量（1 GiB）。月で区切られないので、全体を読める値にする
	copySettle        = time.Minute      // 再開してから、比べ始めるまで動かす時間。件数と合計に出ない変更も読ませる
	copyEvery         = 10 * time.Second // 追いつきを確かめる間
	copyLimit         = 10 * time.Minute // 追いつきを待つ上限
)

// copyConnections は、元の DB とストリームへの、つなぎ。
type copyConnections struct {
	spans  warehouse.Spanner // 元の DB の、データがある期間
	source warehouse.Totaler // 元の DB の件数と合計
	copied warehouse.Totaler // BigQuery の件数と合計
	stream warehouse.Stream

	settle, every, limit time.Duration
}

// sourceStream は、変更を写すストリームの名前を、SOURCE_STREAM から受け取る。
func sourceStream(getenv func(string) string) (string, error) {
	stream := getenv("SOURCE_STREAM")
	if stream == "" {
		return "", errors.New("環境変数 SOURCE_STREAM がありません")
	}
	return stream, nil
}

// sourceDatabaseURL は、元の DB の接続先を、SOURCE_DATABASE_URL から受け取る。
func sourceDatabaseURL(getenv func(string) string) (string, error) {
	url := getenv("SOURCE_DATABASE_URL")
	if url == "" {
		return "", errors.New("環境変数 SOURCE_DATABASE_URL がありません")
	}
	return url, nil
}

// planCopied は、元の DB のデータがある期間から、表の仕事と、集計の仕事を作る。売上がなければ失敗にする
// （何も配らず・何も確かめないまま、成功にしないため）。
func planCopied(ctx context.Context, spans warehouse.Spanner, latestOnly bool) ([]warehouse.Task, []warehouse.AggregateTask, error) {
	aggregates, err := warehouse.PlanAggregates(ctx, spans, warehouse.Aggregates, latestOnly)
	if err != nil {
		return nil, nil, err
	}
	if len(aggregates) == 0 {
		return nil, nil, errors.New("元の DB に、売上のデータがありません")
	}
	tasks, err := warehouse.Plan(ctx, spans, warehouse.Tables, latestOnly)
	if err != nil {
		return nil, nil, err
	}
	return tasks, aggregates, nil
}

// fillFromSource は、手元用に、元の DB（source）の一覧と日次の表をアプリの DB（pool）に写し、DB で直接集計した値を
// 集計テーブルに入れる。写した表 × 月の件数と合計は、元の DB と比べる。BigQuery は使わない（docs/adr/0047-source-databases-cdc.md）。
func fillFromSource(ctx context.Context, pool, source *pgxpool.Pool, options runOptions) error {
	started := time.Now()
	system := postgres.NewSystemSource(source)
	tasks, aggregates, err := planCopied(ctx, system, options.LatestOnly)
	if err != nil {
		return err
	}
	rows, err := warehouse.Deliver(ctx, system, postgres.NewWriter(pool), tasks, postgres.NewDirect(pool), postgres.NewAggregates(pool), aggregates, options.Workers)
	if err != nil {
		return err
	}
	differences, err := warehouse.CheckCopiedInto(ctx, postgres.NewSystemTotals(source), postgres.NewTotals(pool), "DB", tasks, options.Workers)
	if err != nil {
		return err
	}
	if err := differenceError(checkResult{"元の DB と DB", differences}); err != nil {
		return err
	}
	slog.Info("元の DB の表をアプリの DB に写して、直接集計しました", "workers", options.Workers, "latest_only", options.LatestOnly,
		"tasks", len(tasks)+len(aggregates), "rows", rows, "seconds", time.Since(started).Seconds())
	return nil
}

// syncStage は、ストリームを再開し、元の DB と BigQuery の件数と合計がそろうのを待って、停止する。
func syncStage(ctx context.Context, c *copyConnections, options runOptions) error {
	started := time.Now()
	tasks, _, err := planCopied(ctx, c.spans, options.LatestOnly)
	if err != nil {
		return err
	}
	err = warehouse.Sync(ctx, c.stream, func(ctx context.Context) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.settle):
		}
		return warehouse.WaitForCopy(ctx, c.source, c.copied, tasks, c.every, c.limit, options.Workers)
	})
	if err != nil {
		return err
	}
	slog.Info("元の DB の変更を写しました", "workers", options.Workers, "latest_only", options.LatestOnly, "tasks", len(tasks), "seconds", time.Since(started).Seconds())
	return nil
}

// withSource は、BigQuery と、元の DB と、ストリームにつないで run を呼び、終わったら閉じる。
// 本物につなぐ部分は、単体テストを書かない。本番のジョブで確かめる。
func withSource(ctx context.Context, run func(*connections) error) error {
	project := os.Getenv("BIGQUERY_PROJECT_ID")
	if project == "" {
		return errors.New("環境変数 BIGQUERY_PROJECT_ID がありません")
	}
	stream, err := sourceStream(os.Getenv)
	if err != nil {
		return err
	}
	url, err := sourceDatabaseURL(os.Getenv)
	if err != nil {
		return err
	}
	pool, err := db.Connect(ctx, url)
	if err != nil {
		return fmt.Errorf("元の DB: %w", err)
	}
	defer pool.Close()
	service, err := api.NewService(ctx)
	if err != nil {
		return fmt.Errorf("Datastream につなげません: %w", err)
	}
	client, err := bq.NewClient(ctx, project)
	if err != nil {
		return fmt.Errorf("BigQuery につなげません: %w", err)
	}
	defer client.Close()
	checker := bigquery.NewChecker(client, martDataset).WithLimit(copiedBytesBilled)
	return run(&connections{
		checker:    checker,
		detail:     bigquery.NewQueryDetail(client, copiedBytesBilled),
		aggregator: bigquery.NewAggregator(client, martDataset).WithLimit(copiedBytesBilled),
		copying: &copyConnections{
			spans:  postgres.NewSystemSource(pool),
			source: postgres.NewSystemTotals(pool),
			copied: checker,
			stream: datastream.New(service, stream),
			settle: copySettle, every: copyEvery, limit: copyLimit,
		},
	})
}
