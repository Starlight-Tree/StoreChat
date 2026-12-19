package warehouse

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// Landing は、置き場（Cloud Storage か、手元のフォルダ）。システムが出したファイルと送り状がある
// （docs/adr/0046-source-systems.md）。
type Landing interface {
	// Months は、表の、置き場にある月を、昇順に返す。一覧の表は、ファイルがあれば、月がゼロ値の 1 つ。
	Months(ctx context.Context, table Table) ([]Month, error)
	// Manifest は、表のその月の送り状を読む。
	Manifest(ctx context.Context, table Table, month Month) (Manifest, error)
	// Location は、表のその月のデータのファイルの場所。
	Location(table Table, month Month) string
}

// LandedMonths は、表のフォルダにあるファイルの名前から、置き場にある月を、昇順に返す。
// 月は、送り状の名前で数える。一覧の表は、送り状があれば、月がゼロ値の 1 つ。
// 送り状が無いデータのファイルがあれば、表と月を付けたエラーを返す。ほかの名前のファイルは見ない。
func LandedMonths(table Table, names []string) ([]Month, error) {
	monthOf := func(base string) (Month, bool) {
		if table.Whole {
			return Month{}, base == "all"
		}
		month, err := ParseMonth(base)
		return month, err == nil
	}
	var months []Month
	for _, name := range names {
		if base, ok := strings.CutSuffix(name, ".manifest.json"); ok {
			if month, ok := monthOf(base); ok {
				months = append(months, month)
			}
			continue
		}
		base, ok := strings.CutSuffix(name, ".csv")
		if _, known := monthOf(base); ok && known && !slices.Contains(names, ManifestName(name)) {
			label := table.Name
			if !table.Whole {
				label += " " + base
			}
			return nil, fmt.Errorf("%s のデータのファイルに、送り状がありません", label)
		}
	}
	slices.SortFunc(months, func(a, b Month) int { return a.start.Compare(b.start) })
	return months, nil
}

// PlanLoads は、載せる仕事を作る。表の順に、月ごとの表は、置き場にある最初の月から最後の月まで、月の昇順に並べる。
// latestOnly のときは、月ごとの表は最後の月だけ。一覧の表は 1 つ（latestOnly でも）。ファイルがない表は、仕事を作らない。
func PlanLoads(ctx context.Context, landing Landing, tables []Table, latestOnly bool) ([]Task, error) {
	var tasks []Task
	for _, table := range tables {
		months, err := landing.Months(ctx, table)
		if err != nil {
			return nil, fmt.Errorf("%s の置き場を読めません: %w", table.Name, err)
		}
		if len(months) == 0 {
			continue
		}
		if table.Whole {
			tasks = append(tasks, Task{Table: table})
			continue
		}
		first, last := months[0], months[len(months)-1]
		if latestOnly {
			first = last
		}
		for _, month := range Months(first, last) {
			tasks = append(tasks, Task{Table: table, Month: month})
		}
	}
	return tasks, nil
}

// ParseManifest は、送り状の中身を読む。
func ParseManifest(content []byte) (Manifest, error) {
	var manifest Manifest
	if err := json.Unmarshal(content, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("送り状を読めません: %w", err)
	}
	return manifest, nil
}

// landingSpans は、置き場のファイルから、表のデータがある期間を答える。
type landingSpans struct{ landing Landing }

// LandingSpans は、置き場にある月から期間を答える Spanner（集計の仕事の月に使う）。
func LandingSpans(landing Landing) Spanner { return landingSpans{landing} }

// Span は、表のファイルがある最初の月と最後の月を返す。ファイルが無ければ、found が false。
func (s landingSpans) Span(ctx context.Context, table Table) (Month, Month, bool, error) {
	// 呼ぶ側は、名前だけの表を渡すことがある。置き場の場所が決まるように、一覧の定義に直す
	known, err := ParseTable(table.Name)
	if err != nil {
		return Month{}, Month{}, false, err
	}
	months, err := s.landing.Months(ctx, known)
	if err != nil || len(months) == 0 {
		return Month{}, Month{}, false, err
	}
	return months[0], months[len(months)-1], true, nil
}
