package chat

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"storechat/internal/analytics"
)

const ToolClarify = "ask_clarification"

// 聞き返すことの種類
const (
	TopicPeriodAndDimension = "period_and_dimension"
	TopicProduct            = "product"
	TopicDimension          = "dimension" // 期間はあるが、何ごとかが無い
)

const periodAndDimensionQuestion = "いつの売上を、何ごとに見ますか？ 例えば「月別の店舗売上を見せて」のように聞いてください。"

const dimensionQuestion = "何ごとに見ますか？ 例えば「先月の店舗別の売上」のように聞いてください。"

// 聞き返しに並べる商品の数
const shownCandidates = 5

// clarify は、曖昧な質問に聞き返す。返す文に入れるのは決まった文と DB の名前だけで、AI の言葉は入れない。
func (s *Service) clarify(ctx context.Context, raw json.RawMessage) (Reply, error) {
	var input struct {
		Topic   string `json:"topic"`
		Keyword string `json:"keyword"`
	}
	if !decodeStrict(raw, &input) {
		return unsupported(), nil
	}
	switch input.Topic {
	case TopicPeriodAndDimension:
		return Reply{Outcome: Clarify, Message: periodAndDimensionQuestion}, nil
	case TopicDimension:
		return Reply{Outcome: Clarify, Message: dimensionQuestion}, nil
	case TopicProduct:
		matches, err := s.sales.Find(ctx, input.Keyword)
		if err != nil {
			return Reply{}, err
		}
		var products []string
		for _, match := range matches {
			if match.Kind == analytics.ProductEntity {
				products = append(products, match.Name)
			}
		}
		// 1 つに決まるなら聞くことがない。商品ごとの集計は、まだできない
		if len(products) < 2 {
			return unsupported(), nil
		}
		return Reply{Outcome: Clarify, Message: whichProduct(products)}, nil
	default:
		return unsupported(), nil
	}
}

func whichProduct(products []string) string {
	shown, rest := products, ""
	if len(shown) > shownCandidates {
		shown, rest = shown[:shownCandidates], " ほか"
	}
	return fmt.Sprintf("当てはまる商品が %d つあります。どれのことですか？（%s%s）", len(products), strings.Join(shown, "、"), rest)
}
