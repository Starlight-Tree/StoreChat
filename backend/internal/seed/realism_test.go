package seed_test

import (
	"math"
	"testing"
	"time"
)

// 実データ（docs/adr/0058-realistic-seed.md）の傾向に合わせる値と、許す幅（±20%）
const (
	wantYearlyShift = 0.09
	wantSharedCorr  = 0.20
	tolerance       = 0.20
)

// T-422
func TestMonthlyLevelShiftsFromYearToYear(t *testing.T) {
	data := full()

	category := make([]int, len(data.Products)+1)
	for _, product := range data.Products {
		category[product.ID] = product.CategoryID
	}
	monthOf := func(day time.Time) int { return day.Year()*12 + int(day.Month()) - 1 }
	first := monthOf(data.Days[0].Date)
	months := monthOf(data.Days[len(data.Days)-1].Date) - first + 1

	sum := make([][]float64, len(data.Categories)+1)
	count := make([][]float64, len(data.Categories)+1)
	for c := range sum {
		sum[c], count[c] = make([]float64, months), make([]float64, months)
	}
	for _, row := range data.Sales {
		c, k := category[row.ProductID], monthOf(row.Date)-first
		sum[c][k] += float64(row.Units)
		count[c][k]++
	}

	// 6 か月以上ある年だけを使う
	perYear := map[int]int{}
	for k := range months {
		perYear[(first+k)/12]++
	}
	var kept []int
	for k := range months {
		if perYear[(first+k)/12] >= 6 {
			kept = append(kept, k)
		}
	}

	total := 0.0
	for _, cat := range data.Categories {
		level := make(map[int]float64, len(kept))
		for _, k := range kept {
			level[k] = math.Log(sum[cat.ID][k]/count[cat.ID][k] + 1e-9)
		}
		// 暦の月の平均を引く（年が少ない分を sqrt(n/(n-1)) で直す）→ 年の平均を引く
		dev := make(map[int]float64, len(kept))
		for month := range 12 {
			var same []int
			for _, k := range kept {
				if (first+k)%12 == month {
					same = append(same, k)
				}
			}
			if len(same) < 2 {
				continue
			}
			mean := 0.0
			for _, k := range same {
				mean += level[k]
			}
			mean /= float64(len(same))
			n := float64(len(same))
			for _, k := range same {
				dev[k] = (level[k] - mean) * math.Sqrt(n/(n-1))
			}
		}
		byYear := map[int][]int{}
		for _, k := range kept {
			byYear[(first+k)/12] = append(byYear[(first+k)/12], k)
		}
		for _, ks := range byYear {
			mean := 0.0
			for _, k := range ks {
				mean += dev[k]
			}
			mean /= float64(len(ks))
			for _, k := range ks {
				dev[k] -= mean
			}
		}
		squares := 0.0
		for _, k := range kept {
			squares += dev[k] * dev[k]
		}
		sd := math.Sqrt(squares / float64(len(kept)))
		t.Logf("%s: 年ごとのずれ %.3f", cat.Name, sd)
		total += sd
	}

	got := total / float64(len(data.Categories))
	if math.Abs(got-wantYearlyShift) > wantYearlyShift*tolerance {
		t.Errorf("年ごとのずれ（6 カテゴリの平均）: %.3f。%.2f の ±20%% のはず", got, wantYearlyShift)
	}
}

// T-423
func TestCategoriesOfAStoreMoveTogether(t *testing.T) {
	data := full()

	stores, products, days := len(data.Stores), len(data.Products), len(data.Days)
	dayIndex := make(map[time.Time]int, days)
	group := make([]int, days) // 月×曜日
	for d, day := range data.Days {
		dayIndex[day.Date] = d
		group[d] = int(day.Date.Month()-1)*7 + day.DayOfWeek - 1
	}

	logged := make([][]float64, stores*products)
	for i := range logged {
		logged[i] = make([]float64, days)
	}
	for _, row := range data.Sales {
		logged[(row.StoreID-1)*products+row.ProductID-1][dayIndex[row.Date]] = math.Log1p(float64(row.Units))
	}

	// 系列ごとに、月×曜日の平均を引く
	for _, series := range logged {
		var sum, count [12 * 7]float64
		for d, value := range series {
			sum[group[d]] += value
			count[group[d]]++
		}
		for d := range series {
			series[d] -= sum[group[d]] / count[group[d]]
		}
	}

	total := 0.0
	for s := range stores {
		means := make([][]float64, len(data.Categories))
		sizes := make([]float64, len(data.Categories))
		for c := range means {
			means[c] = make([]float64, days)
		}
		for _, product := range data.Products {
			c := product.CategoryID - 1
			sizes[c]++
			for d, value := range logged[s*products+product.ID-1] {
				means[c][d] += value
			}
		}
		for c := range means {
			for d := range means[c] {
				means[c][d] /= sizes[c]
			}
		}
		pairs, sum := 0, 0.0
		for a := range means {
			for b := a + 1; b < len(means); b++ {
				sum += correlation(means[a], means[b])
				pairs++
			}
		}
		total += sum / float64(pairs)
	}

	got := total / float64(stores)
	if math.Abs(got-wantSharedCorr) > wantSharedCorr*tolerance {
		t.Errorf("同じ店のカテゴリ間の相関（店舗の平均）: %.3f。%.2f の ±20%% のはず", got, wantSharedCorr)
	}
}

func correlation(x, y []float64) float64 {
	n := float64(len(x))
	var mx, my float64
	for i := range x {
		mx += x[i]
		my += y[i]
	}
	mx, my = mx/n, my/n
	var sxy, sxx, syy float64
	for i := range x {
		sxy += (x[i] - mx) * (y[i] - my)
		sxx += (x[i] - mx) * (x[i] - mx)
		syy += (y[i] - my) * (y[i] - my)
	}
	return sxy / math.Sqrt(sxx*syy)
}
