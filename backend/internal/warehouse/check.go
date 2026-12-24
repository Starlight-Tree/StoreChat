package warehouse

import (
	"context"
	"fmt"
)

// Totaler は、置き場（BigQuery）の表の、件数と合計を出す。
type Totaler interface {
	// Totals は、表のその月の行（一覧の表は、全部の行）の件数と、表ごとに決めた列の合計を返す。
	Totals(ctx context.Context, table Table, month Month) (Manifest, error)
}

// TableDifference は、確認で違いがあった表と月。
type TableDifference struct {
	Label string   // 「表 月」（一覧の表は、表だけ）
	Items []string // 違う項目と、両方の値
}

// CheckLoaded は、tasks の送り状と、入れた先（name）の件数と合計を比べ、違いがあった表と月だけを、tasks の順に返す。
// 1 つが失敗したら、残りの仕事を新しく始めず、最初の失敗を、表と月を付けて返す。手元の batch local が使う。
func CheckLoaded(ctx context.Context, landing Landing, name string, totals Totaler, tasks []Task, workers int) ([]TableDifference, error) {
	return checkEach(ctx, tasks, workers, Task.label, func(ctx context.Context, task Task) ([]string, error) {
		sent, err := landing.Manifest(ctx, task.Table, task.Month)
		if err != nil {
			return nil, err
		}
		loaded, err := totals.Totals(ctx, task.Table, task.Month)
		if err != nil {
			return nil, err
		}
		return compareTotals(task.Table.Sums(), "送り状", sent, name, loaded), nil
	})
}

// AggregateChecker は、置き場（BigQuery）の中で、集計の表と明細を比べる。
type AggregateChecker interface {
	// CheckAggregate は、集計のその月の分の、違う項目を返す。合っていれば、空。
	CheckAggregate(ctx context.Context, aggregate Aggregate, month Month) ([]string, error)
}

// CheckAggregates は、tasks の集計と月を確かめ、違いがあったものだけを、tasks の順に返す。
// 1 つが失敗したら、残りの仕事を新しく始めず、最初の失敗を、集計と月を付けて返す。
func CheckAggregates(ctx context.Context, checker AggregateChecker, tasks []AggregateTask, workers int) ([]TableDifference, error) {
	return checkEach(ctx, tasks, workers, AggregateTask.label, func(ctx context.Context, task AggregateTask) ([]string, error) {
		return checker.CheckAggregate(ctx, task.Aggregate, task.Month)
	})
}

// checkEach は、tasks を、同時に workers 個までの goroutine で check に渡し、違いがあったものだけを、tasks の順に返す。
func checkEach[T any](ctx context.Context, tasks []T, workers int, label func(T) string,
	check func(context.Context, T) ([]string, error)) ([]TableDifference, error) {
	items, err := mapEach(ctx, tasks, workers, func(ctx context.Context, task T) ([]string, error) {
		found, err := check(ctx, task)
		if err != nil {
			return nil, fmt.Errorf("%s を確かめられません: %w", label(task), err)
		}
		return found, nil
	})
	if err != nil {
		return nil, err
	}
	var differences []TableDifference
	for i, found := range items {
		if len(found) > 0 {
			differences = append(differences, TableDifference{Label: label(tasks[i]), Items: found})
		}
	}
	return differences, nil
}

// compareStores は、2 か所（fromName の from と、toName の to）の件数と合計を比べ、違いがあった表と月だけを、tasks の順に返す。
func compareStores(ctx context.Context, fromName string, from Totaler, toName string, to Totaler, tasks []Task, workers int) ([]TableDifference, error) {
	return checkEach(ctx, tasks, workers, Task.label, func(ctx context.Context, task Task) ([]string, error) {
		sent, err := from.Totals(ctx, task.Table, task.Month)
		if err != nil {
			return nil, err
		}
		received, err := to.Totals(ctx, task.Table, task.Month)
		if err != nil {
			return nil, err
		}
		return compareTotals(task.Table.Sums(), fromName, sent, toName, received), nil
	})
}

// AggregateTotaler は、集計の表の、件数と合計を出す。
type AggregateTotaler interface {
	// AggregateTotals は、集計の表のその月の行の件数と、足し算できる列の合計を返す。
	AggregateTotals(ctx context.Context, aggregate Aggregate, month Month) (Manifest, error)
}

// StoreTotals は、表と集計の表の、件数と合計を出す（BigQuery と、アプリの DB）。
type StoreTotals interface {
	Totaler
	AggregateTotaler
}

// CheckDelivered は、置き場（BigQuery）とアプリの DB の件数と合計を、日次の表・一覧（tasks）と集計の表（aggregates）で比べ、
// 違いがあった表と月だけを返す。
func CheckDelivered(ctx context.Context, loaded, app StoreTotals, tasks []Task, aggregates []AggregateTask, workers int) ([]TableDifference, error) {
	tables, err := compareStores(ctx, "BigQuery", loaded, "DB", app, tasks, workers)
	if err != nil {
		return nil, err
	}
	aggregated, err := checkEach(ctx, aggregates, workers, AggregateTask.label, func(ctx context.Context, task AggregateTask) ([]string, error) {
		from, err := loaded.AggregateTotals(ctx, task.Aggregate, task.Month)
		if err != nil {
			return nil, err
		}
		to, err := app.AggregateTotals(ctx, task.Aggregate, task.Month)
		if err != nil {
			return nil, err
		}
		return compareTotals(task.Aggregate.Sums(), "BigQuery", from, "DB", to), nil
	})
	if err != nil {
		return nil, err
	}
	return append(tables, aggregated...), nil
}

// compareTotals は、2 か所の件数と合計を比べ、違う項目を返す。合計が片方に無い列も、違いにする。
func compareTotals(columns []string, fromName string, from Manifest, toName string, to Manifest) []string {
	var items []string
	if from.Rows != to.Rows {
		items = append(items, fmt.Sprintf("件数（%s %d、%s %d）", fromName, from.Rows, toName, to.Rows))
	}
	for _, column := range columns {
		a, inFrom := from.Sums[column]
		b, inTo := to.Sums[column]
		switch {
		case !inFrom:
			items = append(items, fmt.Sprintf("%s（%sに合計がありません）", column, fromName))
		case !inTo:
			items = append(items, fmt.Sprintf("%s（%sに合計がありません）", column, toName))
		case a != b:
			items = append(items, fmt.Sprintf("%s（%s %d、%s %d）", column, fromName, a, toName, b))
		}
	}
	return items
}
