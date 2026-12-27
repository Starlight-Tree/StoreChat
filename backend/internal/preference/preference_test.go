package preference_test

import (
	"testing"

	"storechat/internal/analytics"
	"storechat/internal/preference"
)

// T-613: 種類ごとの、聞き返すことと、覚えている答えと、答えに出す 1 行（docs/adr/0077-remembered-answers.md）
func TestTexts(t *testing.T) {
	store, category := []analytics.Dimension{analytics.Store}, []analytics.Dimension{analytics.Category}
	for name, c := range map[string]struct {
		saved               preference.Preference
		asked, answer, text string
	}{
		"どの商品か": {preference.Preference{Kind: preference.Product, Word: "バター", ProductName: "有塩バター"},
			"「バター」は、どの商品か", "有塩バター", "「バター」は、有塩バター"},
		"何ごとか": {preference.Preference{Kind: preference.Dimension, Value: preference.Value{GroupBy: store}},
			"売上を、何ごとに見るか", "店舗別", "売上は、店舗別"},
		"いつの何ごとか": {preference.Preference{Kind: preference.PeriodAndDimension, Value: preference.Value{GroupBy: category, Period: analytics.ThisMonth}},
			"いつの売上を、何ごとに見るか", "今月・カテゴリ別", "売上は、今月・カテゴリ別"},
		"期間の指定なし": {preference.Preference{Kind: preference.PeriodAndDimension, Value: preference.Value{GroupBy: store}},
			"いつの売上を、何ごとに見るか", "直近 3 か月・店舗別", "売上は、直近 3 か月・店舗別"},
		"どの商品の予測か": {preference.Preference{Kind: preference.ForecastProduct, ProductName: "牛乳"},
			"どの商品の予測を見るか", "牛乳", "予測は、牛乳"},
		"比べ方": {preference.Preference{Kind: preference.Compare, Value: preference.Value{Compare: analytics.PreviousYear}},
			"ひと月の売上を、何と比べるか", "前の年の同じ月", "ひと月の売上は、前の年の同じ月と比べる"},
		"無くなった商品": {preference.Preference{Kind: preference.Product, Word: "バター"},
			"「バター」は、どの商品か", "今は無い商品", "「バター」は、今は無い商品"},
	} {
		if asked, answer, text := c.saved.Asked(), c.saved.Answer(), c.saved.Text(); asked != c.asked || answer != c.answer || text != c.text {
			t.Errorf("%s: %q %q %q", name, asked, answer, text)
		}
	}
}

// T-607: 覚えられる期間は、「今月」などの呼び方か、指定なしだけ
func TestOnlyRelativePeriodsAreRememberable(t *testing.T) {
	for period, want := range map[analytics.RelativePeriod]bool{
		"": true, analytics.ThisMonth: true, analytics.LastMonth: true, analytics.Last4Weeks: true, "2025-09": false, "none": false,
	} {
		if preference.Rememberable(period) != want {
			t.Errorf("%q: %v のはず", period, want)
		}
	}
}
