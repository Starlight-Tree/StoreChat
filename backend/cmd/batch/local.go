package main

// batch local の段。元の DB の表か、手元の置き場のフォルダのファイルを、アプリの DB に入れ、DB で直接集計する
// （BigQuery は使わない。docs/adr/0046-source-systems.md・0047-source-databases-cdc.md）。

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
	"storechat/internal/warehouse/files"
	"storechat/internal/warehouse/postgres"
)

// planLoads は、置き場にあるファイルから、入れる仕事を作る。ファイルが 1 つも無ければ、失敗にする
// （何も入れず・何も確かめないまま、成功にしないため）。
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
	if err := recordGeneratedOn(ctx, pool, options); err != nil {
		return err
	}
	slog.Info("置き場のファイルを DB に入れて、直接集計しました", "workers", options.Workers, "latest_only", options.LatestOnly,
		"tasks", len(tasks)+len(aggregates), "rows", rows, "seconds", time.Since(started).Seconds())
	return nil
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
	if err := recordGeneratedOn(ctx, pool, options); err != nil {
		return err
	}
	slog.Info("元の DB の表をアプリの DB に写して、直接集計しました", "workers", options.Workers, "latest_only", options.LatestOnly,
		"tasks", len(tasks)+len(aggregates), "rows", rows, "seconds", time.Since(started).Seconds())
	return nil
}
