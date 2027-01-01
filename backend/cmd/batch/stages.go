package main

// run が流す段の並びと、写したあとの段（集計する・配る・確かめる・突き合わせる）と、それがつなぐ先（docs/adr/0047-source-databases-cdc.md）。

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
	"storechat/internal/warehouse/bigquery"
	"storechat/internal/warehouse/postgres"
)

type connections struct {
	checker    *bigquery.Checker
	detail     warehouse.Source // 配る明細を、BigQuery から読む
	aggregator *bigquery.Aggregator
	copying    *copyConnections
}

func (c *connections) plan(ctx context.Context, options runOptions) ([]warehouse.Task, []warehouse.AggregateTask, error) {
	return planSource(ctx, c.copying.spans, options)
}

// deliver は、BigQuery の一覧・日次の表・集計の表を、アプリの DB に配る。
func deliver(ctx context.Context, c *connections, pool *pgxpool.Pool, options runOptions) error {
	started := time.Now()
	tasks, aggregates, err := c.plan(ctx, options)
	if err != nil {
		return err
	}
	rows, err := warehouse.Deliver(ctx, c.detail, postgres.NewWriter(pool), tasks, c.aggregator, postgres.NewAggregates(pool), aggregates, options.Workers)
	if err != nil {
		return err
	}
	if err := recordGeneratedOn(ctx, pool, options); err != nil {
		return err
	}
	slog.Info("アプリの DB に配りました", "workers", options.Workers, "latest_only", options.LatestOnly, "lookback", options.Lookback,
		"tasks", len(tasks)+len(aggregates), "rows", rows, "seconds", time.Since(started).Seconds())
	return nil
}

var japan = time.FixedZone("JST", 9*60*60)

// recordGeneratedOn は、全期間を配ったあと、「データを作った日」を今日（日本の日付）にする。
// データを作り直したら全期間を配り直すので、ここで書く。最後の月だけのとき（毎日の実行）は、データの最後の日が追いついたときだけ
// 今日にする（毎日、前の日の分が足されるため。docs/adr/0090-daily-synthetic-data.md）。
func recordGeneratedOn(ctx context.Context, pool *pgxpool.Pool, options runOptions) error {
	writer, today := postgres.NewWriter(pool), time.Now().In(japan)
	if options.LatestOnly {
		return writer.AdvanceGeneratedOn(ctx, today)
	}
	return writer.RecordGeneratedOn(ctx, today)
}

func checkAll(ctx context.Context, c *connections, pool *pgxpool.Pool, options runOptions) error {
	started := time.Now()
	tasks, aggregateTasks, err := c.plan(ctx, options)
	if err != nil {
		return err
	}
	copied, err := warehouse.CheckCopied(ctx, c.copying.source, c.copying.copied, tasks, options.Workers)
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
		checkResult{"写し（元の DB と BigQuery）", copied},
		checkResult{"集計（明細と集計の表）", aggregated},
		checkResult{"配り（BigQuery とアプリの DB）", delivered},
	); err != nil {
		return err
	}
	slog.Info("確かめました。違いはありません", "workers", options.Workers, "tasks", len(tasks)+len(aggregateTasks), "seconds", time.Since(started).Seconds())
	return nil
}

type checkResult struct {
	name        string
	differences []warehouse.TableDifference
}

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

type pipeline struct {
	sync, aggregate, deliver, check func(context.Context) error
}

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
	spans, latestOnly := options.within(c.copying.spans)
	tasks, err := warehouse.PlanAggregates(ctx, spans, warehouse.Aggregates, latestOnly)
	if err != nil {
		return err
	}
	if len(tasks) == 0 {
		return errors.New("集計する売上がありません（元の DB に、売上がない）")
	}
	if err := warehouse.AggregateAll(ctx, c.aggregator, tasks, options.Workers); err != nil {
		return err
	}
	slog.Info("集計しました", "workers", options.Workers, "latest_only", options.LatestOnly, "lookback", options.Lookback, "tasks", len(tasks), "seconds", time.Since(started).Seconds())
	return nil
}

// verifyStage は、DB の集計テーブルを、DB の明細から直接集計した値と突き合わせる。
func verifyStage(ctx context.Context, pool *pgxpool.Pool, options runOptions) error {
	started := time.Now()
	spans, latestOnly := options.within(postgres.NewSource(pool))
	tasks, err := warehouse.PlanAggregates(ctx, spans, warehouse.Aggregates, latestOnly)
	if err != nil {
		return err
	}
	if err := verifyAggregates(ctx, postgres.NewVerifier(pool), tasks, options.Workers); err != nil {
		return err
	}
	slog.Info("突き合わせました。違いはありません", "workers", options.Workers, "tasks", len(tasks), "seconds", time.Since(started).Seconds())
	return nil
}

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
