// Package preference は、その人の覚えている設定（docs/adr/0077-remembered-answers.md）の、種類・中身・画面に出す文。
// 覚えるのは、子の preference/postgres。入口は preference/http。いつ覚え、いつ使うかは、chat が決める。
package preference

import (
	"time"

	"storechat/internal/analytics"
)

// Kind は、設定の種類。Compare のほかは、聞き返しへの答え。
type Kind string

const (
	Product            Kind = "product"              // どの商品か。言葉ごとに 1 つ
	Dimension          Kind = "dimension"            // 何ごとに見るか
	PeriodAndDimension Kind = "period_and_dimension" // いつの、何ごとか
	ForecastProduct    Kind = "forecast_product"     // どの商品の予測か
	Compare            Kind = "compare"              // 比べ方。本人がページで選ぶ
)

// MaxAnswers は、1 人が覚えられる、聞き返しへの答えの数の上限。
const MaxAnswers = 50

// Value は、設定の中身。種類に要る項目だけを入れる。
type Value struct {
	ProductID int                      `json:"product_id,omitempty"`
	GroupBy   []analytics.Dimension    `json:"group_by,omitempty"`
	Period    analytics.RelativePeriod `json:"period,omitempty"` // 空なら、期間の指定なし
	Compare   analytics.Comparison     `json:"compare,omitempty"`
}

// Preference は、覚えている設定の 1 つ。
type Preference struct {
	ID           int64
	Kind         Kind
	Word         string // 商品の言葉。Product だけ
	Value        Value
	ProductName  string // 覚えた商品の、今の名前。DB から読む。商品が無くなっていれば空
	RememberedAt time.Time
}

// 覚えられる期間の呼び方。日付は、古くなるので覚えない
var periods = map[analytics.RelativePeriod]string{
	"":                   "直近 3 か月", // 指定がないときの、集計の既定
	analytics.ThisMonth:  "今月",
	analytics.LastMonth:  "先月",
	analytics.Last4Weeks: "直近 4 週",
}

var comparisons = map[analytics.Comparison]string{
	analytics.PreviousMonth: "前の月",
	analytics.PreviousYear:  "前の年の同じ月",
}

// Rememberable は、期間を覚えてよいか。空は、期間の指定なし。
func Rememberable(period analytics.RelativePeriod) bool {
	_, ok := periods[period]
	return ok
}

// Asked は、聞き返すこと（「「バター」は、どの商品か」）。
func (p Preference) Asked() string {
	switch p.Kind {
	case Product:
		return "「" + p.Word + "」は、どの商品か"
	case Dimension:
		return "売上を、何ごとに見るか"
	case PeriodAndDimension:
		return "いつの売上を、何ごとに見るか"
	case ForecastProduct:
		return "どの商品の予測を見るか"
	default:
		return "ひと月の売上を、何と比べるか"
	}
}

// Answer は、覚えている答え（「有塩バター」「今月・カテゴリ別」）。
func (p Preference) Answer() string {
	switch p.Kind {
	case Product, ForecastProduct:
		if p.ProductName == "" {
			return "今は無い商品"
		}
		return p.ProductName
	case Dimension:
		return analytics.DimensionText(p.Value.GroupBy)
	case PeriodAndDimension:
		return periods[p.Value.Period] + "・" + analytics.DimensionText(p.Value.GroupBy)
	default:
		return comparisons[p.Value.Compare]
	}
}

// Text は、答えに出す 1 行（「「バター」は、有塩バター」）。
func (p Preference) Text() string {
	switch p.Kind {
	case Product:
		return "「" + p.Word + "」は、" + p.Answer()
	case Dimension, PeriodAndDimension:
		return "売上は、" + p.Answer()
	case ForecastProduct:
		return "予測は、" + p.Answer()
	default:
		return "ひと月の売上は、" + p.Answer() + "と比べる"
	}
}
