package warehouse

import (
	"context"
	"encoding/csv"
	"fmt"
	"strings"
)

// Verifier は、集計と月ごとに、DB の集計テーブルが、DB の明細から直接集計した値と、どれだけ違うかを調べる。
type Verifier interface {
	// Verify は、違う行の数を返す（値が違う行・足りない行・余る行が、それぞれ 1 つ。同じなら 0）。
	Verify(ctx context.Context, aggregate Aggregate, month Month) (int64, error)
}

// Difference は、突き合わせで、違いがあった集計と月。
type Difference struct {
	Aggregate Aggregate
	Month     Month
	Rows      int64 // 違う行の数
}

// CountDifferences は、直接集計の CSV と、集計テーブルの CSV（どちらも、同じ列の順で、見出しなし）を比べ、違う行の数を返す。
// 行は、先頭の keyColumns 列で見分ける。並びは問わない。値が違う行・どちらかにしかない行が、それぞれ 1 つ。
// 同じキーの行が 2 つあるときや、キーの列が足りない行があるときは、数えずに失敗にする。
func CountDifferences(direct, stored string, keyColumns int) (int64, error) {
	directRows, err := rowsByKey(direct, keyColumns)
	if err != nil {
		return 0, fmt.Errorf("直接集計の CSV: %w", err)
	}
	storedRows, err := rowsByKey(stored, keyColumns)
	if err != nil {
		return 0, fmt.Errorf("集計テーブルの CSV: %w", err)
	}
	var differences int64
	for key, values := range directRows {
		if other, ok := storedRows[key]; !ok || other != values {
			differences++ // 値が違うか、集計テーブルに足りない
		}
	}
	for key := range storedRows {
		if _, ok := directRows[key]; !ok {
			differences++ // 集計テーブルに余る
		}
	}
	return differences, nil
}

// rowsByKey は、CSV の行を、キー（先頭の keyColumns 列）から、残りの列（つなげた文字）への対応にする。
func rowsByKey(text string, keyColumns int) (map[string]string, error) {
	reader := csv.NewReader(strings.NewReader(text))
	reader.FieldsPerRecord = -1
	records, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	rows := make(map[string]string, len(records))
	for _, record := range records {
		if len(record) < keyColumns {
			return nil, fmt.Errorf("キーの列が足りない行があります: %q", strings.Join(record, ","))
		}
		key := strings.Join(record[:keyColumns], ",")
		if _, ok := rows[key]; ok {
			return nil, fmt.Errorf("同じキーの行が 2 つあります: %q", key)
		}
		rows[key] = strings.Join(record[keyColumns:], ",")
	}
	return rows, nil
}

// VerifyAll は、tasks を、同時に workers 個までの goroutine で突き合わせ、違いがあった集計と月だけを、tasks の順に返す。
// 1 つが失敗したら、残りの仕事を新しく始めず、最初の失敗を、集計と月を付けて返す。
func VerifyAll(ctx context.Context, verifier Verifier, tasks []AggregateTask, workers int) ([]Difference, error) {
	counts := make([]int64, len(tasks))
	indexes := make([]int, len(tasks))
	for i := range indexes {
		indexes[i] = i
	}
	err := forEach(ctx, indexes, workers, func(ctx context.Context, i int) error {
		task := tasks[i]
		rows, err := verifier.Verify(ctx, task.Aggregate, task.Month)
		if err != nil {
			return fmt.Errorf("%s %s を突き合わせられません: %w", task.Aggregate.Name, task.Month, err)
		}
		counts[i] = rows // 仕事ごとに別の場所に書くので、競合しない
		return nil
	})
	if err != nil {
		return nil, err
	}
	var differences []Difference
	for i, rows := range counts {
		if rows > 0 {
			differences = append(differences, Difference{Aggregate: tasks[i].Aggregate, Month: tasks[i].Month, Rows: rows})
		}
	}
	return differences, nil
}
