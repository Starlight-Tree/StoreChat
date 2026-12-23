package seed_test

import (
	"testing"

	"storechat/internal/dbtest"
	"storechat/internal/warehouse"
)

// T-447: 元の DB に、気象のシステムのスキーマで気温の表が入る。入れ直しても、同じ行は書き換えない
func TestWriteDatabaseWritesTheWeather(t *testing.T) {
	pool := dbtest.New(t)
	data := short()
	writeDatabase(t, pool, warehouse.Systems)

	var mean int64
	for _, row := range data.Weather {
		mean += int64(row.MeanTenths)
	}
	if got := number(t, pool, "SELECT count(*) FROM weather.weather_daily"); got != int64(len(data.Weather)) || got == 0 {
		t.Errorf("気温: %d 行（期待は %d）", got, len(data.Weather))
	}
	if got := number(t, pool, "SELECT sum(mean_temp_tenths) FROM weather.weather_daily"); got != mean {
		t.Errorf("実績の合計: %d（期待は %d）", got, mean)
	}

	version := func() int64 {
		return number(t, pool, "SELECT sum(xmin::text::bigint)::bigint FROM weather.weather_daily")
	}
	before := version()
	writeDatabase(t, pool, warehouse.Systems)
	if after := version(); after != before {
		t.Errorf("同じデータなのに、行が書き換わりました: %d → %d", before, after)
	}
}
