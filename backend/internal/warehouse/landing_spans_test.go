package warehouse_test

import (
	"context"
	"errors"
	"testing"

	"storechat/internal/warehouse"
)

// T-335: 集計の仕事の月は、置き場の売上のファイルがある最初の月から最後の月まで。「最後の月だけ」の指定では最後の月だけ
func TestAggregateMonthsFollowTheSalesFilesInTheLanding(t *testing.T) {
	landing := &fakeLanding{months: map[string][]string{"sales_daily": {"2026-07", "2026-09"}, "inventory_daily": {"2026-01"}}}
	aggregates := []warehouse.Aggregate{{Name: "agg_store_month"}}
	for _, c := range []struct {
		latestOnly bool
		want       string
	}{{false, "2026-07 2026-08 2026-09"}, {true, "2026-09"}} {
		tasks, err := warehouse.PlanAggregates(context.Background(), warehouse.LandingSpans(landing), aggregates, c.latestOnly)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, task := range tasks {
			if got != "" {
				got += " "
			}
			got += task.Month.String()
		}
		if got != c.want {
			t.Errorf("最後の月だけ %v: %q（期待は %q）", c.latestOnly, got, c.want)
		}
	}

	none, err := warehouse.PlanAggregates(context.Background(), warehouse.LandingSpans(&fakeLanding{}), aggregates, false)
	if err != nil || len(none) != 0 {
		t.Errorf("売上のファイルがない: %v %v", none, err)
	}
	boom := errors.New("置き場に届きません")
	if _, err := warehouse.PlanAggregates(context.Background(), warehouse.LandingSpans(&fakeLanding{err: boom}), aggregates, false); !errors.Is(err, boom) {
		t.Errorf("エラー: %v", err)
	}
}
