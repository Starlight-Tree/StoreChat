package warehouse

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// Register は、レジの API（docs/adr/0046-source-systems.md）。
type Register interface {
	// Period は、レジのデータがある最初の月と最後の月を返す。
	Period(ctx context.Context) (first, last Month, err error)
	// Export は、表のその月（一覧の表は全部）の CSV の作成を依頼して受け取り、解いた中身と、レジが数えた件数・合計を返す。
	Export(ctx context.Context, table Table, month Month) ([]byte, Manifest, error)
}

// LandingWriter は、置き場にファイルを置く。
type LandingWriter interface {
	Put(ctx context.Context, name string, content []byte) error
}

// PlanReceive は、受け取る仕事を作る。レジの表だけ。月ごとの表は、レジのデータがある最初の月から最後の月まで。
// latestOnly のときは、最後の月だけ。一覧の表は 1 つずつ。
func PlanReceive(ctx context.Context, register Register, latestOnly bool) ([]Task, error) {
	first, last, err := register.Period(ctx)
	if err != nil {
		return nil, fmt.Errorf("レジのデータがある期間を調べられません: %w", err)
	}
	if latestOnly {
		first = last
	}
	var tasks []Task
	for _, table := range Tables {
		switch {
		case table.System != SystemPOS:
		case table.Whole:
			tasks = append(tasks, Task{Table: table})
		default:
			for _, month := range Months(first, last) {
				tasks = append(tasks, Task{Table: table, Month: month})
			}
		}
	}
	return tasks, nil
}

// ReceiveAll は、tasks を、同時に workers 個までの goroutine で受け取り、置き場にファイルと送り状を置く。
// 受け取ったファイルの件数か合計が、レジが返した数と違うときは、置かない。同じ名前は上書きする。
// 1 つが失敗したら、残りの仕事を新しく始めず、最初の失敗を、表と月を付けて返す。
func ReceiveAll(ctx context.Context, register Register, landing LandingWriter, tasks []Task, workers int) error {
	return forEach(ctx, tasks, workers, func(ctx context.Context, task Task) error {
		if err := receive(ctx, register, landing, task); err != nil {
			return fmt.Errorf("%s を受け取れません: %w", task.label(), err)
		}
		return nil
	})
}

func receive(ctx context.Context, register Register, landing LandingWriter, task Task) error {
	content, sent, err := register.Export(ctx, task.Table, task.Month)
	if err != nil {
		return err
	}
	counted, err := countCSV(content, task.Table.Sums())
	if err != nil {
		return err
	}
	if items := compareTotals(task.Table.Sums(), "レジ", sent, "ファイル", counted); len(items) > 0 {
		return errors.New("件数か合計が違います: " + strings.Join(items, "、"))
	}

	// 送り状は、データのファイルを置き終えてから置く
	name := task.Table.File(task.Month)
	if err := landing.Put(ctx, name, content); err != nil {
		return err
	}
	body, err := json.Marshal(sent)
	if err != nil {
		return err
	}
	return landing.Put(ctx, ManifestName(name), append(body, '\n'))
}

// countCSV は、見出しの行つきの CSV の、件数と、columns の合計を数える。
func countCSV(content []byte, columns []string) (Manifest, error) {
	reader := csv.NewReader(bytes.NewReader(content))
	header, err := reader.Read()
	if err != nil {
		return Manifest{}, fmt.Errorf("見出しの行を読めません: %w", err)
	}
	var counted Manifest
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			return counted, nil
		}
		if err != nil {
			return Manifest{}, fmt.Errorf("CSV を読めません: %w", err)
		}
		counted.Rows++
		for _, column := range columns {
			at := slices.Index(header, column)
			if at < 0 {
				return Manifest{}, fmt.Errorf("%s の列がありません", column)
			}
			value, err := strconv.ParseInt(record[at], 10, 64)
			if err != nil {
				return Manifest{}, fmt.Errorf("%s の値が整数ではありません: %w", column, err)
			}
			if counted.Sums == nil {
				counted.Sums = map[string]int64{}
			}
			counted.Sums[column] += value
		}
	}
}
