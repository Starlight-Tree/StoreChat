package seed

import (
	"bytes"
	_ "embed"
	"encoding/csv"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
)

// 気温（docs/adr/0062-weather.md）。気象庁の観測値と平年値を、scripts/fetch-weather.py で weather.csv に置いてある。
//
//go:embed weather.csv
var weatherFile []byte

const (
	heatThreshold = 150  // 飲料が気温に反応し始める気温（0.1℃ 単位。15℃）
	heatResponse  = 0.06 // 15℃ を超えた分の、平年との差 1℃ あたりの、飲料の需要の変わり方（対数）
	categoryDrink = 1    // 飲料
)

// Weather は、地域 × 日の気温（0.1℃ 単位の整数。263 は 26.3℃）。気象のシステムの表。
type Weather struct {
	Date         time.Time
	RegionID     int
	MeanTenths   int // 日平均気温（実績）
	NormalTenths int // 日平均気温の平年値（1991〜2020 年）
}

// temperatureEffect は、その日の需要に掛ける倍率。飲料だけが、15℃ を超えた分の平年との差に反応する。
func temperatureEffect(categoryID, meanTenths, normalTenths int) float64 {
	if categoryID != categoryDrink {
		return 1
	}
	above := max(meanTenths-heatThreshold, 0) - max(normalTenths-heatThreshold, 0)
	return math.Exp(float64(heatResponse * float64(above) / 10))
}

// makeWeather は、データの期間の気温を、日 × 地域の順に入れる。ファイルに無い日があれば止める（ファイルの作り直しが要る）。
func (g *generator) makeWeather() {
	byKey, err := readWeather(weatherFile)
	if err != nil {
		panic(err)
	}
	g.drinkHeat = make([][]float64, len(regions))
	for r := range regions {
		g.drinkHeat[r] = make([]float64, len(g.data.Days))
	}
	for d, day := range g.data.Days { // 月ごとの表は、日付の順に並べる（files.go が月に分ける）
		for r, region := range regions {
			row, ok := byKey[weatherKey{day.Date, region.ID}]
			if !ok {
				panic(fmt.Sprintf("気温のファイルに %s・地域 %d がありません（scripts/fetch-weather.py で作り直す）", day.Date.Format(time.DateOnly), region.ID))
			}
			g.data.Weather = append(g.data.Weather, row)
			g.drinkHeat[r][d] = temperatureEffect(categoryDrink, row.MeanTenths, row.NormalTenths)
		}
	}
}

type weatherKey struct {
	date   time.Time
	region int
}

// readWeather は、気温のファイルを読む。気温は「26.3」の形を、小数の計算をせずに 263 にする。
func readWeather(content []byte) (map[weatherKey]Weather, error) {
	reader := csv.NewReader(bytes.NewReader(content))
	reader.Comment = '#'
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("気温のファイルを読めません: %w", err)
	}
	if len(records) == 0 || strings.Join(records[0], ",") != "day_date,region_id,mean_temp,normal_temp" {
		return nil, fmt.Errorf("気温のファイルの見出しが違います")
	}
	out := make(map[weatherKey]Weather, len(records)-1)
	for i, record := range records[1:] {
		date, err := time.Parse(time.DateOnly, record[0])
		if err != nil {
			return nil, fmt.Errorf("気温のファイルの %d 行目: %w", i+2, err)
		}
		region, err := strconv.Atoi(record[1])
		if err != nil {
			return nil, fmt.Errorf("気温のファイルの %d 行目: %w", i+2, err)
		}
		mean, err := tenths(record[2])
		if err != nil {
			return nil, fmt.Errorf("気温のファイルの %d 行目: %w", i+2, err)
		}
		normal, err := tenths(record[3])
		if err != nil {
			return nil, fmt.Errorf("気温のファイルの %d 行目: %w", i+2, err)
		}
		out[weatherKey{date, region}] = Weather{Date: date, RegionID: region, MeanTenths: mean, NormalTenths: normal}
	}
	return out, nil
}

// tenths は、小数 1 けたの気温（「-1.5」「26.3」）を、0.1℃ 単位の整数にする。
func tenths(text string) (int, error) {
	whole, fraction, ok := strings.Cut(text, ".")
	if !ok || len(fraction) != 1 {
		return 0, fmt.Errorf("気温は小数 1 けたのはず: %q", text)
	}
	value, err := strconv.Atoi(whole + fraction)
	if err != nil {
		return 0, fmt.Errorf("気温を読めません: %q", text)
	}
	return value, nil
}
