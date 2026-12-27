package chat

import (
	"encoding/json"

	"storechat/internal/preference"
)

const ToolClarify = "ask_clarification"

// 聞き返すことの種類
const (
	TopicPeriodAndDimension = "period_and_dimension"
	TopicDimension          = "dimension" // 期間はあるが、何ごとかが無い
)

const periodAndDimensionQuestion = "いつの売上を、何ごとに見ますか？ 例えば「月別の店舗売上を見せて」のように聞いてください。"

const dimensionQuestion = "何ごとに見ますか？ 例えば「先月の店舗別の売上」のように聞いてください。"

// clarifyInput は、ask_clarification の引数。期間は、質問で言われたもの。
type clarifyInput struct {
	Topic string `json:"topic"`
	periodInput
}

// asks は、何を聞き返すか。期間が言われていれば、残りは切り口だけ。
func (c clarifyInput) asks() preference.Kind {
	if c.Topic == TopicDimension || c.given() {
		return preference.Dimension
	}
	return preference.PeriodAndDimension
}

// clarify は、曖昧な質問に聞き返す。どの商品かの聞き返しは、集計と予測がする（products.go）。
func clarify(raw json.RawMessage) Reply {
	var input clarifyInput
	if !decodeStrict(raw, &input) {
		return unsupported()
	}
	switch input.Topic {
	case TopicPeriodAndDimension:
		return Reply{Outcome: Clarify, Message: periodAndDimensionQuestion, asked: input.asks()}
	case TopicDimension:
		return Reply{Outcome: Clarify, Message: dimensionQuestion, asked: input.asks()}
	default:
		return unsupported()
	}
}
