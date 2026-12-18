// Package warehouse は、DB のデータを分析用の置き場（BigQuery）に写して集計する、日次のバッチの型と流れ
// （docs/adr/0042-warehouse-batch.md）。
package warehouse

import (
	"errors"
	"fmt"
	"time"
)

// ErrInvalidMonth は、月の指定が「2026-09」の形でないことを表す。
var ErrInvalidMonth = errors.New("月の指定に誤りがあります")

// monthLayout は、月を書く形（年 4 桁・月 2 桁）。
const monthLayout = "2006-01"

// Month は、写す・集計する単位の 1 か月。
type Month struct {
	start time.Time // その月の最初の日
}

// ParseMonth は、「2026-09」の形の文字を、月にする。
func ParseMonth(text string) (Month, error) {
	start, err := time.Parse(monthLayout, text)
	if err != nil {
		return Month{}, fmt.Errorf("%w: %q（例: 2026-09）", ErrInvalidMonth, text)
	}
	return Month{start: start}, nil
}

// Start は、その月の最初の日。
func (m Month) Start() time.Time { return m.start }

// End は、次の月の最初の日。この日は、月に含まない。
func (m Month) End() time.Time { return m.start.AddDate(0, 1, 0) }

// Partition は、BigQuery の月の区切りの名前（「表$202609」の $ の後ろ）。
func (m Month) Partition() string { return m.start.Format("200601") }

// String は、「2026-09」の形。
func (m Month) String() string { return m.start.Format(monthLayout) }
