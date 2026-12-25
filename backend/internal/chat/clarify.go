package chat

import (
	"encoding/json"
)

const ToolClarify = "ask_clarification"

// 聞き返すことの種類
const (
	TopicPeriodAndDimension = "period_and_dimension"
	TopicDimension          = "dimension" // 期間はあるが、何ごとかが無い
)

const periodAndDimensionQuestion = "いつの売上を、何ごとに見ますか？ 例えば「月別の店舗売上を見せて」のように聞いてください。"

const dimensionQuestion = "何ごとに見ますか？ 例えば「先月の店舗別の売上」のように聞いてください。"

// clarify は、曖昧な質問に聞き返す。どの商品かの聞き返しは、集計と予測がする（products.go）。
func clarify(raw json.RawMessage) Reply {
	var input struct {
		Topic string `json:"topic"`
	}
	if !decodeStrict(raw, &input) {
		return unsupported()
	}
	switch input.Topic {
	case TopicPeriodAndDimension:
		return Reply{Outcome: Clarify, Message: periodAndDimensionQuestion}
	case TopicDimension:
		return Reply{Outcome: Clarify, Message: dimensionQuestion}
	default:
		return unsupported()
	}
}
