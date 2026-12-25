package chat

import (
	"fmt"
	"math"
	"strconv"
	"time"

	"storechat/internal/forecast"
)

/* ---------- 予測 ---------- */

func forecastPaper(paper *Paper, report forecast.Forecast) {
	chart := &PaperChart{Type: ChartLine, Title: "販売数の実績と予測", Unit: "個"}
	actual := PaperSeries{Name: "実績"}
	predicted := PaperSeries{Name: "予測", Dashed: true}
	for _, day := range report.Actuals {
		chart.Labels = append(chart.Labels, day.Date.Format("01-02"))
		actual.Values = append(actual.Values, value(float64(day.Units)))
		predicted.Values = append(predicted.Values, nil)
	}
	var total float64
	for i, day := range report.Predictions {
		chart.Labels = append(chart.Labels, day.Date.Format("01-02"))
		actual.Values = append(actual.Values, nil)
		predicted.Values = append(predicted.Values, value(day.Units))
		// 実績の最後の日から、予測の線をつなぐ
		if i == 0 && len(report.Actuals) > 0 {
			last := float64(report.Actuals[len(report.Actuals)-1].Units)
			predicted.Values[len(report.Actuals)-1] = &last
		}
		total += day.Units
	}
	chart.Series = []PaperSeries{actual, predicted}
	paper.Chart = chart
	paper.Table = PaperTable{Columns: []PaperColumn{{Label: "日付"}, {Label: "予測（個）", Numeric: true}}}
	shown := report.Predictions[:min(len(report.Predictions), PaperTableRows)]
	for _, day := range shown {
		paper.Table.Rows = append(paper.Table.Rows, []string{day.Date.Format(time.DateOnly), decimal(day.Units, 1)})
	}
	if len(report.Predictions) > len(shown) {
		paper.Table.Note = fmt.Sprintf("全 %d 日のうち、最初の %d 日。全部は、答えの表から CSV で保存できます。", len(report.Predictions), len(shown))
	}
	if n := len(report.Predictions); n > 0 {
		paper.Summary = fmt.Sprintf("%sの先 %d 日の販売数の予測は、合計 %s 個（1 日あたり %s 個）。",
			spaced(forecastSubject(report)), n, decimal(total, 1), decimal(total/float64(n), 1))
	}
}

func accuracyPaper(paper *Paper, summary forecast.Summary) {
	paper.Table = PaperTable{Columns: []PaperColumn{{Label: "方法"}, {Label: "RMSSE（小さいほど当たる）", Numeric: true}}, Rows: [][]string{
		{"予測（" + summary.Method + "）", decimal(summary.Accuracy.Score, 3)},
		{"7 日前の値（基準）", decimal(summary.Accuracy.BaselineScore, 3)},
	}, Note: fmt.Sprintf("%d 商品のうち %d 商品で、7 日前の値より当たった。", summary.Products, summary.Better)}
	paper.Chart = &PaperChart{Type: ChartBar, Title: "予測の誤差（RMSSE）", Labels: []string{"予測", "7 日前の値"},
		Series: []PaperSeries{{Name: "RMSSE", Values: []*float64{value(summary.Accuracy.Score), value(summary.Accuracy.BaselineScore)}}}}
	if summary.Accuracy.BaselineScore > 0 {
		paper.Summary = fmt.Sprintf("予測の誤差は、7 日前の値%s（%d 商品のうち %d 商品で当たった）。",
			comparedError(summary.Accuracy.Score/summary.Accuracy.BaselineScore), summary.Products, summary.Better)
	}
}

// comparedError は、誤差の比を「より 20.0% 小さい」の形にする。丸めて 0.0% なら「と同じ」。
func comparedError(ratio float64) string {
	percent := strconv.FormatFloat(math.Abs(1-ratio)*100, 'f', 1, 64)
	switch {
	case percent == "0.0":
		return "と同じ"
	case ratio > 1:
		return "より " + percent + "% 大きい"
	}
	return "より " + percent + "% 小さい"
}
