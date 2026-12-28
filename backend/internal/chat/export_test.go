package chat

import "storechat/internal/forecast"

// GuideQuestion は、テストから、ガイドの質問の文を作る（T-150）。
// 予測の題は、答えと同じく、店舗と商品の名前から作る（store が空なら全店舗の合計）。
func GuideQuestion(r GuideRequest, store, product string) string {
	result := forecast.Forecast{Product: forecast.Named{Name: product}}
	if store != "" {
		result.Store = &forecast.Named{Name: store}
	}
	return r.question(forecastSubject(result))
}

// ConditionsOf は、テストから、「どう計算した？」の条件を作る（T-656）。
func ConditionsOf(reply Reply) []Condition { return conditionsOf(reply) }
