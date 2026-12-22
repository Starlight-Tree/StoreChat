package main

// 手元の置き場のフォルダのファイルから始める段（batch local。docs/adr/0046-source-systems.md）。

import (
	"context"
	"errors"

	"storechat/internal/warehouse"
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
