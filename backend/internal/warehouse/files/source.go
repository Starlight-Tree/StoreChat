package files

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"

	"storechat/internal/warehouse"
)

// 手元では、置き場のファイルを、そのまま配る元にする（BigQuery の代わり）。
var _ warehouse.Source = (*Landing)(nil)

// ReadMonth は、表のその月のファイルを、見出しを除いた CSV にして w に書き、行数を返す。
func (l *Landing) ReadMonth(_ context.Context, table warehouse.Table, month warehouse.Month, w io.Writer) (int64, error) {
	return l.copyRows(table, month, w)
}

// ReadAll は、一覧の表のファイルを、同じ形にして w に書き、行数を返す。
func (l *Landing) ReadAll(_ context.Context, table warehouse.Table, w io.Writer) (int64, error) {
	return l.copyRows(table, warehouse.Month{}, w)
}

func (l *Landing) copyRows(table warehouse.Table, month warehouse.Month, w io.Writer) (int64, error) {
	file, err := os.Open(l.Location(table, month))
	if err != nil {
		return 0, err
	}
	defer file.Close()

	in, out := csv.NewReader(file), csv.NewWriter(w)
	in.ReuseRecord = true
	if _, err := in.Read(); err != nil {
		return 0, fmt.Errorf("見出しの行を読めません: %w", err)
	}
	var rows int64
	for {
		record, err := in.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return 0, err
		}
		if err := out.Write(record); err != nil {
			return 0, err
		}
		rows++
	}
	out.Flush()
	return rows, out.Error()
}
