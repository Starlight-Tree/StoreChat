package forecast_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"storechat/internal/dbtest"
	"storechat/internal/domain/forecast"
	forecastdb "storechat/internal/forecast"
)

// T-75。データは e2e/fixture.sql
func TestOmittingTheStoreAddsUpAllStores(t *testing.T) {
	reader := forecastdb.NewReader(dbtest.WithFixture(t))
	get := func(query forecast.Query) forecast.Forecast {
		t.Helper()
		result, err := reader.Get(context.Background(), query)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Actuals) != 28 || len(result.Predictions) != 28 {
			t.Fatalf("実績 %d 日・予測 %d 日", len(result.Actuals), len(result.Predictions))
		}
		return result
	}
	expectDay := func(name string, got time.Time, want string) {
		t.Helper()
		if got.Format(time.DateOnly) != want {
			t.Errorf("%s: %s（期待は %s）", name, got.Format(time.DateOnly), want)
		}
	}

	all := get(forecast.Query{ProductID: 101, HorizonDays: 28})
	if all.Store != nil || all.Product.Name != "牛乳 1L" {
		t.Errorf("全店舗: %+v %+v", all.Product, all.Store)
	}
	expectDay("実績の最初の日", all.Actuals[0].Date, "2026-11-03")
	expectDay("実績の最後の日", all.Actuals[27].Date, "2026-11-30")
	expectDay("予測の最初の日", all.Predictions[0].Date, "2026-12-01")
	// 11/30 の実績は 3 + 9、予測は 1 日に 2 + 4。売上がない日は 0
	if all.Actuals[27].Units != 12 || all.Actuals[0].Units != 0 || all.Predictions[0].Units != 6 {
		t.Errorf("実績 %d・%d、予測 %v", all.Actuals[27].Units, all.Actuals[0].Units, all.Predictions[0].Units)
	}

	shibuyaID := 2
	shibuya := get(forecast.Query{ProductID: 101, StoreID: &shibuyaID, HorizonDays: 28})
	if shibuya.Store == nil || shibuya.Store.Name != "渋谷店" {
		t.Fatalf("店舗: %+v", shibuya.Store)
	}
	if shibuya.Actuals[27].Units != 9 || shibuya.Predictions[0].Units != 4 {
		t.Errorf("渋谷店: 実績 %d、予測 %v", shibuya.Actuals[27].Units, shibuya.Predictions[0].Units)
	}
}

// T-74 の境界: 列の型（smallint）に入らない大きな店舗の番号も、エラーではなく「ない」とする
func TestHugeStoreNumberIsNotFound(t *testing.T) {
	reader := forecastdb.NewReader(dbtest.WithFixture(t))

	huge := 40000
	_, err := reader.Get(context.Background(), forecast.Query{ProductID: 101, StoreID: &huge, HorizonDays: 28})
	if !errors.Is(err, forecast.ErrNotFound) {
		t.Errorf("ErrNotFound のはず: %v", err)
	}
}
