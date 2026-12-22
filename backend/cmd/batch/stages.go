package main

// 写したあとの段（配る・確かめる）と、それがつなぐ先（docs/adr/0047-source-databases-cdc.md）。

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"storechat/internal/warehouse"
	"storechat/internal/warehouse/bigquery"
	"storechat/internal/warehouse/postgres"
)

// connections は、BigQuery と、元の DB とストリームへの、つなぎ。
type connections struct {
	checker    *bigquery.Checker
	detail     warehouse.Source // 配る明細を、BigQuery から読む
	aggregator *bigquery.Aggregator
	copying    *copyConnections
}

// plan は、配る・確かめる仕事を作る。
func (c *connections) plan(ctx context.Context, latestOnly bool) ([]warehouse.Task, []warehouse.AggregateTask, error) {
	return planCopied(ctx, c.copying.spans, latestOnly)
}

// deliver は、BigQuery の一覧・日次の表・集計の表を、アプリの DB に配る。
func deliver(ctx context.Context, c *connections, pool *pgxpool.Pool, options runOptions) error {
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

// checkAll は、写し（元の DB と BigQuery）・集計（明細と集計の表）・配り（BigQuery とアプリの DB）を確かめ、
// 違いがあれば失敗にする。
func checkAll(ctx context.Context, c *connections, pool *pgxpool.Pool, options runOptions) error {
	started := time.Now()
	tasks, aggregateTasks, err := c.plan(ctx, options.LatestOnly)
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
