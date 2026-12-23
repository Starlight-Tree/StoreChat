package seed_test

import (
	"encoding/csv"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"storechat/internal/seed"
)

// 気温のファイルの 1 行（気温は 0.1℃ 単位の整数）
type weatherRow struct {
	date         time.Time
	region       int
	mean, normal int
}

// readWeatherFile は、気温のファイルを読む。気温は「26.3」の形を、263 にする（小数の計算をしない）。
func readWeatherFile(t *testing.T) []weatherRow {
	t.Helper()
	file, err := os.Open("weather.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	reader := csv.NewReader(file)
	reader.Comment = '#'
	records, err := reader.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(records[0], ","); got != "day_date,region_id,mean_temp,normal_temp" {
		t.Fatalf("見出しが %q", got)
	}
	tenths := func(text string) int {
		whole, fraction, ok := strings.Cut(text, ".")
		if !ok || len(fraction) != 1 {
			t.Fatalf("気温は小数 1 けたのはず: %q", text)
		}
		value, err := strconv.Atoi(whole + fraction)
		if err != nil {
			t.Fatal(err)
		}
		return value
	}
	var rows []weatherRow
	for _, record := range records[1:] {
		date, err := time.Parse(time.DateOnly, record[0])
		if err != nil {
			t.Fatal(err)
		}
		region, err := strconv.Atoi(record[1])
		if err != nil {
			t.Fatal(err)
		}
		rows = append(rows, weatherRow{date, region, tenths(record[2]), tenths(record[3])})
	}
	return rows
}

// T-442
func TestWeatherFileCoversEveryDayOfEveryRegion(t *testing.T) {
	rows := readWeatherFile(t)
	config := seed.Default()
	days := int(config.To.Sub(config.From).Hours()/24) + 1
	if len(rows) != 4*days {
		t.Errorf("行の数: %d。4 地域 × %d 日＝%d のはず", len(rows), days, 4*days)
	}
	seen := map[weatherRow]bool{}
	for _, row := range rows {
		key := weatherRow{date: row.date, region: row.region}
		if seen[key] {
			t.Errorf("%s・地域 %d が 2 回あります", row.date.Format(time.DateOnly), row.region)
		}
		seen[key] = true
		for _, value := range []int{row.mean, row.normal} {
			if value < -100 || value > 400 {
				t.Errorf("%s・地域 %d: 気温 %d（0.1℃）が −10〜40℃ の外です", row.date.Format(time.DateOnly), row.region, value)
			}
		}
	}
	for day := config.From; !day.After(config.To); day = day.AddDate(0, 0, 1) {
		for region := 1; region <= 4; region++ {
			if !seen[weatherRow{date: day, region: region}] {
				t.Errorf("%s・地域 %d がありません", day.Format(time.DateOnly), region)
			}
		}
	}
}

// T-443
func TestWeatherTableMatchesTheFile(t *testing.T) {
	rows := readWeatherFile(t)
	data := full()
	if len(data.Weather) != len(rows) {
		t.Fatalf("気温の表の行の数: %d。ファイルは %d 行", len(data.Weather), len(rows))
	}
	want := map[weatherRow]weatherRow{}
	for _, row := range rows {
		want[weatherRow{date: row.date, region: row.region}] = row
	}
	for _, got := range data.Weather {
		key := weatherRow{date: got.Date, region: got.RegionID}
		file, ok := want[key]
		if !ok {
			t.Fatalf("%s・地域 %d は、ファイルにありません", got.Date.Format(time.DateOnly), got.RegionID)
		}
		if got.MeanTenths != file.mean || got.NormalTenths != file.normal {
			t.Errorf("%s・地域 %d: 表は %d・%d、ファイルは %d・%d", got.Date.Format(time.DateOnly), got.RegionID,
				got.MeanTenths, got.NormalTenths, file.mean, file.normal)
		}
	}
}

// T-444
func TestOnlyBeveragesReactToHeatAboveFifteenDegrees(t *testing.T) {
	const beverages, produce, deli = 1, 3, 4
	for _, c := range []struct {
		name                   string
		category, mean, normal int
		want                   float64
	}{
		{"暑い日の飲料", beverages, 300, 250, math.Exp(0.06 * 5.0)},
		{"涼しい日の飲料", beverages, 220, 250, math.Exp(0.06 * -3.0)},
		{"平年が 15℃ 以下で、実績が 20℃ の飲料", beverages, 200, 100, math.Exp(0.06 * 5.0)},
		{"15℃ 以下どうしの飲料", beverages, 140, 60, 1},
		{"暑い日の青果", produce, 300, 250, 1},
		{"暑い日の惣菜", deli, 300, 250, 1},
	} {
		if got := seed.TemperatureEffect(c.category, c.mean, c.normal); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("%s: %.6f。%.6f のはず", c.name, got, c.want)
		}
	}
}

// T-445
func TestBeverageSalesFollowTheHeat(t *testing.T) {
	data := full()

	category := make([]int, len(data.Products)+1)
	for _, product := range data.Products {
		category[product.ID] = product.CategoryID
	}
	region := make([]int, len(data.Stores)+1)
	for _, store := range data.Stores {
		region[store.ID] = store.RegionID
	}
	dayIndex := make(map[time.Time]int, len(data.Days))
	for d, day := range data.Days {
		dayIndex[day.Date] = d
	}
	heat := make([][]float64, 5) // 地域 × 日の、気温の効きの項（℃）
	for r := range heat {
		heat[r] = make([]float64, len(data.Days))
	}
	for _, row := range data.Weather {
		above := func(tenths int) float64 { return float64(max(tenths-150, 0)) / 10 }
		heat[row.RegionID][dayIndex[row.Date]] = above(row.MeanTenths) - above(row.NormalTenths)
	}

	units := make([][][]float64, len(data.Categories)+1) // カテゴリ × 店舗 × 日
	for c := range units {
		units[c] = make([][]float64, len(data.Stores)+1)
		for s := range units[c] {
			units[c][s] = make([]float64, len(data.Days))
		}
	}
	for _, row := range data.Sales {
		units[category[row.ProductID]][row.StoreID][dayIndex[row.Date]] += float64(row.Units)
	}

	// 店×月の平均を引いた、店ごとの合計の対数を、同じく平均を引いた気温の効きに当てる
	months := map[int][]int{}
	for d, day := range data.Days {
		key := day.Date.Year()*12 + int(day.Date.Month())
		months[key] = append(months[key], d)
	}
	slope := func(c int) float64 {
		var sxy, sxx float64
		for _, store := range data.Stores {
			for _, days := range months {
				var my, mx float64
				for _, d := range days {
					my += math.Log1p(units[c][store.ID][d])
					mx += heat[store.RegionID][d]
				}
				my /= float64(len(days))
				mx /= float64(len(days))
				for _, d := range days {
					x := heat[store.RegionID][d] - mx
					sxy += x * (math.Log1p(units[c][store.ID][d]) - my)
					sxx += x * x
				}
			}
		}
		return sxy / sxx
	}

	// 暑さは入庫の量に入れない（ADR-0062）ので、暑い日は欠品で売れる数が頭打ちになり、
	// 売上で測る傾きは 0.06 より小さく出る。0.06 以下で、その半分以上を見る
	if got := slope(1); got < 0.03 || got > 0.06 {
		t.Errorf("飲料の傾き: %.4f。0.03〜0.06（0.06 以下で、その半分以上）のはず", got)
	}
	for _, cat := range data.Categories[1:] {
		if got := slope(cat.ID); math.Abs(got) > 0.01 {
			t.Errorf("%sの傾き: %.4f。−0.01〜0.01 のはず", cat.Name, got)
		}
	}
}
