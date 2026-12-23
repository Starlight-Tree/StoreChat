package warehouse_test

import (
	"context"
	"slices"
	"testing"

	"storechat/internal/warehouse"
)

// T-446: 気温の表は、気象のシステムの日ごとの表。写せる表に入り、置き場のファイルと明細のデータセットが決まる（docs/adr/0062-weather.md）
func TestWeatherIsADailyTableOfTheWeatherSystem(t *testing.T) {
	table, err := warehouse.ParseTable("weather_daily")
	if err != nil {
		t.Fatal(err)
	}
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	if table.System != warehouse.SystemWeather || table.Whole || table.Dataset() != "storechat_raw_weather" ||
		table.File(month) != "weather/weather_daily/2026-09.csv" ||
		!slices.Equal(table.Sums(), []string{"mean_temp_tenths", "normal_temp_tenths"}) {
		t.Errorf("システム %q、一覧 %v、データセット %q、ファイル %q、合計の列 %v",
			table.System, table.Whole, table.Dataset(), table.File(month), table.Sums())
	}
	if !slices.Contains(warehouse.Systems, warehouse.SystemWeather) {
		t.Error("全部のシステム（warehouse.Systems）に、気象が入っていません")
	}
	if !slices.ContainsFunc(warehouse.Tables, func(listed warehouse.Table) bool { return listed.Name == "weather_daily" }) {
		t.Error("写せる表の一覧（warehouse.Tables）に入っていません")
	}
}

// T-448: 気温の表の件数と合計が、送り状と置き場（BigQuery）で合わなければ、違いとして返す（バッチは、違いがあれば失敗で終わる）
func TestCheckLoadedNamesTheWeatherWhenTheTotalsDiffer(t *testing.T) {
	month, err := warehouse.ParseMonth("2026-09")
	if err != nil {
		t.Fatal(err)
	}
	tasks := []warehouse.Task{{Table: table(t, "weather_daily"), Month: month}}
	sums := map[string]int64{"mean_temp_tenths": 28650, "normal_temp_tenths": 27180}
	landing := &fakeLanding{manifests: map[string]warehouse.Manifest{"weather_daily 2026-09": {Rows: 120, Sums: sums}}}

	differences, err := warehouse.CheckLoaded(context.Background(), landing, "BigQuery", fakeTotals{totals: map[string]warehouse.Manifest{
		"weather_daily 2026-09": {Rows: 120, Sums: map[string]int64{"mean_temp_tenths": 28649, "normal_temp_tenths": 27180}},
	}}, tasks, 1)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := describeDifferences(differences), "weather_daily 2026-09: mean_temp_tenths（送り状 28650、BigQuery 28649）"; got != want {
		t.Errorf("違い:\n%s\n期待:\n%s", got, want)
	}

	differences, err = warehouse.CheckLoaded(context.Background(), landing, "BigQuery",
		fakeTotals{totals: map[string]warehouse.Manifest{"weather_daily 2026-09": {Rows: 120, Sums: sums}}}, tasks, 1)
	if err != nil || len(differences) != 0 {
		t.Errorf("合っているときは違いなし: %v %v", differences, err)
	}
}
