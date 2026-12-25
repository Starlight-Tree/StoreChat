package warehouse

import (
	"context"
	"fmt"
)

// Spanner は、写す元に、表のデータがある期間を尋ねる。
type Spanner interface {
	// Span は、表のデータがある最初の月と最後の月を返す。データが 1 行もないときは、found が false。
	Span(ctx context.Context, table Table) (first, last Month, found bool, err error)
}

// lookbackSpans は、最後の月と、その前の months か月に絞った期間を答える Spanner。
type lookbackSpans struct {
	spans  Spanner
	months int
}

// Lookback は、spans の期間を、最後の月と、その前の months か月に絞る（データがある最初の月より前にはしない）。
// 月をまたいで遅れて届いたデータを、毎日の実行で拾うため（docs/adr/0042-warehouse-batch.md）。
func Lookback(spans Spanner, months int) Spanner { return lookbackSpans{spans, months} }

func (l lookbackSpans) Span(ctx context.Context, table Table) (Month, Month, bool, error) {
	first, last, found, err := l.spans.Span(ctx, table)
	if err != nil || !found {
		return first, last, found, err
	}
	if from := last.start.AddDate(0, -l.months, 0); from.After(first.start) {
		first = Month{start: from}
	}
	return first, last, true, nil
}

// Plan は、写す仕事を作る。表の順に、月ごとの表は、データがある最初の月から最後の月まで、月の昇順に並べる。
// latestOnly のときは、月ごとの表は最後の月だけ。データがない月ごとの表は、仕事を作らない。
// 一覧の表（Whole）は、期間を尋ねずに、毎回 1 つ作る（latestOnly でも）。
func Plan(ctx context.Context, spans Spanner, tables []Table, latestOnly bool) ([]Task, error) {
	var tasks []Task
	for _, table := range tables {
		if table.Whole {
			tasks = append(tasks, Task{Table: table})
			continue
		}
		first, last, found, err := spans.Span(ctx, table)
		if err != nil {
			return nil, fmt.Errorf("%s のデータの期間を調べられません: %w", table.Name, err)
		}
		if !found {
			continue
		}
		if latestOnly {
			first = last
		}
		for _, month := range Months(first, last) {
			tasks = append(tasks, Task{Table: table, Month: month})
		}
	}
	return tasks, nil
}
