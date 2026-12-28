// Package claude は、Claude API に、質問に合う道具を選ばせる（docs/adr/0008-chat-model.md）。
// 道具の名前や、決めた内容の型は、親の chat にある。
package claude

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"

	"storechat/internal/chat"
)

// DefaultModel は、使うモデル（docs/adr/0038-chat-model-haiku.md）。
const DefaultModel = "claude-haiku-5-5"

// Client は、Claude API に道具を選ばせる。
type Client struct {
	client anthropic.Client
	model  string
}

// New は、model を使う。キーと接続先は、環境変数 ANTHROPIC_API_KEY・ANTHROPIC_BASE_URL。
func New(model string) *Client {
	return &Client{
		client: anthropic.NewClient(option.WithRequestTimeout(20*time.Second), option.WithMaxRetries(1)),
		model:  model,
	}
}

// Choose は、質問に合う道具を 1 つ選ばせる。
func (c *Client) Choose(ctx context.Context, question string, data chat.DataPeriod) (chat.Decision, chat.Tokens, error) {
	return c.ChooseFollowUp(ctx, question, data, nil)
}

// ChooseFollowUp は、続きの質問のとき、直前の質問と、そのとき選んだ集計も渡して、道具を 1 つ選ばせる。
// 直前は、質問のあとの別の文のかたまりで渡す（質問は、最初のかたまりのまま）。previous が nil なら、Choose と同じ。
func (c *Client) ChooseFollowUp(ctx context.Context, question string, data chat.DataPeriod, previous *chat.Previous) (chat.Decision, chat.Tokens, error) {
	message := []anthropic.BetaContentBlockParamUnion{anthropic.NewBetaTextBlock(question)}
	if previous != nil {
		message = append(message, anthropic.NewBetaTextBlock(chat.PreviousText(previous)))
	}
	params := anthropic.BetaMessageNewParams{
		Model:     c.model,
		MaxTokens: 4096, // 考えた分も含む上限
		System:    []anthropic.BetaTextBlockParam{{Text: chat.Instructions(data)}},
		Messages:  []anthropic.BetaMessageParam{anthropic.NewBetaUserMessage(message...)},
		Tools:     tools(previous),
		ToolChoice: anthropic.BetaToolChoiceUnionParam{OfAuto: &anthropic.BetaToolChoiceAutoParam{
			DisableParallelToolUse: anthropic.Bool(true),
		}},
	}
	if !strings.HasPrefix(c.model, "claude-haiku-4") { // Haiku 4.5 は effort を受け付けない
		params.OutputConfig = anthropic.BetaOutputConfigParam{Effort: anthropic.BetaOutputConfigEffortLow}
	}
	// 安全の判定で断られたら、サーバー側の代替モデルが答える。対応するモデルだけに付ける
	if c.model == "claude-opus-5-5" || c.model == "claude-sonnet-5-5" {
		params.Betas = []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01}
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
	}

	response, err := c.client.Beta.Messages.New(ctx, params)
	if err != nil {
		return chat.Decision{}, chat.Tokens{}, fmt.Errorf("Claude API: %w", err)
	}
	tokens := chat.Tokens{
		Model:  string(response.Model),
		Input:  int(response.Usage.InputTokens),
		Output: int(response.Usage.OutputTokens),
	}
	if response.StopReason == anthropic.BetaStopReasonRefusal {
		return chat.Decision{Tool: chat.ToolRefuse, Input: json.RawMessage(`{"reason":"forbidden_request"}`)}, tokens, nil
	}
	for _, block := range response.Content {
		if use, ok := block.AsAny().(anthropic.BetaToolUseBlock); ok {
			return chat.Decision{Tool: use.Name, Input: json.RawMessage(use.JSON.Input.Raw())}, tokens, nil
		}
	}
	return chat.Decision{}, tokens, nil
}

// tools は、共通の道具の定義を、Claude API の型にする。引数は全部必須にして、書いた順に送る。厳格モードの AI は、
// 任意の引数を定義の順にしか書けないので、任意にすると、後ろの引数を先に書いたときに、前の引数が抜ける
func tools(previous *chat.Previous) []anthropic.BetaToolUnionParam {
	definitions := chat.ToolsFor(previous)
	converted := make([]anthropic.BetaToolUnionParam, len(definitions))
	for i, one := range definitions {
		converted[i] = anthropic.BetaToolUnionParam{OfTool: &anthropic.BetaToolParam{
			Name:        one.Name,
			Description: anthropic.String(one.Description),
			Strict:      anthropic.Bool(true),
			InputSchema: anthropic.BetaToolInputSchemaParam{
				Properties:  append(chat.Arguments{}, one.Arguments...),
				Required:    one.Required(),
				ExtraFields: map[string]any{"additionalProperties": false},
			},
		}}
	}
	return converted
}
