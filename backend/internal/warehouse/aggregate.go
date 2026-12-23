package warehouse

import (
	"context"
	"fmt"
)

// Aggregate は、集計の 1 つ。名前は、BigQuery と DB の集計テーブルの名前と同じ。
type Aggregate struct {
	Name string
}

// Aggregates は、流せる集計。足す集計は、BigQuery の SQL（bigquery）・直接集計の SQL と突き合わせの形（postgres）・DB の集計テーブルがそろっていること。
var Aggregates = []Aggregate{{Name: "agg_store_month"}, {Name: "agg_product_month"}, {Name: "agg_store_product_month"}, {Name: "agg_store_hour_month"}}

// aggregateSumColumns は、集計の表の、足し算できて合計を比べる列。
var aggregateSumColumns = map[string][]string{
	"agg_store_month":         {"sales_amount", "units", "customers", "received", "member_amount"},
	"agg_product_month":       {"sales_amount", "units"},
	"agg_store_product_month": {"sales_amount", "units"},
	"agg_store_hour_month":    {"sales_amount"},
}

// Sums は、合計を比べる列。
func (a Aggregate) Sums() []string { return aggregateSumColumns[a.Name] }

// AggregateTask は、集計を流す仕事の 1 つの単位（集計 × 月）。
type AggregateTask struct {
	Aggregate Aggregate
	Month     Month
}

// label は、エラーに付ける、仕事の呼び名（「集計 月」）。
func (t AggregateTask) label() string { return t.Aggregate.Name + " " + t.Month.String() }

// Aggregator は、置き場（BigQuery）の中で、集計のその月の分を集計して、置き換える。
type Aggregator interface {
	Aggregate(ctx context.Context, aggregate Aggregate, month Month) error
}

// salesTable は、集計する月の範囲を決める表。集計は、売上がある月について作る。
// 元の DB の期間は、システムの名前のスキーマから調べるので、システムも要る。
var salesTable = Table{Name: "sales_daily", System: SystemPOS}

// PlanAggregates は、集計を流す仕事を作る。集計の順に、DB の売上がある最初の月から最後の月まで、月の昇順に並べる。
// latestOnly のときは、最後の月だけ。売上が 1 行もないときは、仕事を作らない。
func PlanAggregates(ctx context.Context, spans Spanner, aggregates []Aggregate, latestOnly bool) ([]AggregateTask, error) {
	first, last, found, err := spans.Span(ctx, salesTable)
	if err != nil {
		return nil, fmt.Errorf("%s のデータの期間を調べられません: %w", salesTable.Name, err)
	}
	if !found {
		return nil, nil
	}
	if latestOnly {
		first = last
	}
	var tasks []AggregateTask
	for _, aggregate := range aggregates {
		for _, month := range Months(first, last) {
			tasks = append(tasks, AggregateTask{Aggregate: aggregate, Month: month})
		}
	}
	return tasks, nil
}

// AggregateAll は、tasks を、同時に workers 個までの goroutine で流す。
// 1 つが失敗したら、残りの仕事を新しく始めず、最初の失敗を、集計と月を付けて返す（動いている仕事には、止めるよう ctx で伝える）。
func AggregateAll(ctx context.Context, aggregator Aggregator, tasks []AggregateTask, workers int) error {
	return forEach(ctx, tasks, workers, func(ctx context.Context, task AggregateTask) error {
		if err := aggregator.Aggregate(ctx, task.Aggregate, task.Month); err != nil {
			return fmt.Errorf("%s %s を集計できません: %w", task.Aggregate.Name, task.Month, err)
		}
		return nil
	})
}
