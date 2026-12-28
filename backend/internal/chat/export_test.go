package chat

import (
	"context"

	"storechat/internal/forecast"
)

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

// VerifiedDecision は、テストから、確かめ済みの質問の照合だけをする（T-707）。登録に無ければ ok が false。
func VerifiedDecision(ctx context.Context, s *Service, question string) (decision Decision, ok bool, err error) {
	first, last, err := s.sales.DataPeriod(ctx)
	if err != nil {
		return decision, false, err
	}
	return s.verify(ctx, asker{}, question, DataPeriod{First: first, Last: last})
}

// ScopedConditionsOf は、テストから、店舗を足した「どう計算した？」の条件を作る（T-711）。
func ScopedConditionsOf(ctx context.Context, reply Reply) []Condition {
	return scopedConditions(ctx, reply)
}
