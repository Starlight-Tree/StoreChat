// Package gemini は、Gemini API に、質問に合う道具を選ばせる。手元でだけ使う（docs/adr/0036-gemini-local.md）。
// 指示文と道具の定義は、Claude と同じもの（親の chat にある）。
package gemini

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"google.golang.org/genai"
	"google.golang.org/genai/interactions/models/interactions"
	"google.golang.org/genai/interactions/models/operations"
	"google.golang.org/genai/interactions/retry"

	"storechat/internal/chat"
)

// DefaultModel は、使うモデル（docs/adr/0036-gemini-local.md）。無料枠で使える。
const DefaultModel = "gemini-3.5-flash-lite"

const timeout = 20 * time.Second

// Client は、Gemini API に道具を選ばせる。
type Client struct {
	client *genai.Client
	model  string
}

// New は、key と model を使う。接続先は、環境変数 GOOGLE_GEMINI_BASE_URL があればそこ。
func New(ctx context.Context, key, model string) (*Client, error) {
	// Backend を決めておく。省くと、環境変数しだいで有料の Vertex AI につながる
	client, err := genai.NewClient(ctx, &genai.ClientConfig{APIKey: key, Backend: genai.BackendGeminiAPI})
	if err != nil {
		return nil, fmt.Errorf("Gemini API: %w", err)
	}
	return &Client{client: client, model: model}, nil
}

// Choose は、質問に合う道具を 1 つ選ばせる。
func (c *Client) Choose(ctx context.Context, question string, data chat.DataPeriod) (chat.Decision, chat.Tokens, error) {
	return c.ChooseFollowUp(ctx, question, data, nil)
}

// ChooseFollowUp は、続きの質問のとき、直前の質問と集計も、質問のあとの別の文で渡す。previous が nil なら、Choose と同じ。
func (c *Client) ChooseFollowUp(ctx context.Context, question string, data chat.DataPeriod, previous *chat.Previous) (chat.Decision, chat.Tokens, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	input := interactions.NewInteractionsInput(question)
	if previous != nil {
		input = interactions.NewInteractionsInput([]interactions.Content{
			interactions.NewContent(interactions.TextContent{Text: question}),
			interactions.NewContent(interactions.TextContent{Text: chat.PreviousText(previous)}),
		})
	}
	functions, err := tools(previous)
	if err != nil {
		return chat.Decision{}, chat.Tokens{}, fmt.Errorf("Gemini API: %w", err)
	}
	choice := interactions.NewToolChoice(interactions.ToolChoiceTypeAuto)
	level := interactions.ThinkingLevelLow
	response, err := c.client.Interactions.Create(ctx, operations.CreateInteractionRequest{
		Body: operations.NewCreateInteractionRequestBody(interactions.CreateModelInteraction{
			Model:             interactions.Model(c.model),
			Input:             &input,
			SystemInstruction: new(chat.Instructions(data)),
			Tools:             functions,
			Store:             new(false), // 会話を Google の側に残さない
			GenerationConfig:  &interactions.GenerationConfig{ToolChoice: &choice, ThinkingLevel: &level},
		}),
	}, operations.WithRetries(retryOnce()))
	if err != nil {
		return chat.Decision{}, chat.Tokens{}, fmt.Errorf("Gemini API: %w", err)
	}
	interaction := response.Interaction
	if interaction == nil {
		return chat.Decision{}, chat.Tokens{}, errors.New("Gemini API: 返事がありません")
	}
	switch interaction.Status {
	case interactions.InteractionStatusCompleted, interactions.InteractionStatusRequiresAction, interactions.InteractionStatusIncomplete:
	default:
		return chat.Decision{}, chat.Tokens{}, fmt.Errorf("Gemini API: 返事の状態が %q です", interaction.Status)
	}
	tokens := c.tokens(interaction.Usage)
	for _, step := range interaction.Steps {
		if call := step.FunctionCallStep; call != nil {
			arguments, err := json.Marshal(call.Arguments)
			if err != nil {
				return chat.Decision{}, tokens, fmt.Errorf("Gemini API: %w", err)
			}
			return chat.Decision{Tool: call.Name, Input: arguments}, tokens, nil
		}
	}
	return chat.Decision{}, tokens, nil
}

// tokens は、使った量。考えた分は、出力に数える。Model は、費用の表と合うように、指定した名前を入れる。
func (c *Client) tokens(usage *interactions.Usage) chat.Tokens {
	count := func(n *int) int {
		if n == nil {
			return 0
		}
		return *n
	}
	if usage == nil {
		return chat.Tokens{Model: c.model}
	}
	return chat.Tokens{
		Model:  c.model,
		Input:  count(usage.TotalInputTokens),
		Output: count(usage.TotalOutputTokens) + count(usage.TotalThoughtTokens),
	}
}

// retryOnce は、混んでいるとき（429・5XX など）を、1 回だけやり直す（SDK の既定は 4 回）。
func retryOnce() retry.Config {
	once := 1
	return retry.Config{
		Strategy:              "attempt-count-backoff",
		Backoff:               &retry.BackoffStrategy{InitialInterval: 500, MaxInterval: 2000, Exponent: 2, MaxElapsedTime: int(timeout.Milliseconds())},
		RetryConnectionErrors: true,
		MaxRetries:            &once,
	}
}

// tools は、共通の道具の定義を、Gemini API の型にする。引数が無い道具には、parameters を付けない。
// parameters は、先に JSON にして渡す。SDK の書き出しは、引数の並びを保つ MarshalJSON を呼ばない。
func tools(previous *chat.Previous) ([]interactions.Tool, error) {
	definitions := chat.ToolsFor(previous)
	converted := make([]interactions.Tool, len(definitions))
	for i, one := range definitions {
		function := interactions.Function{Name: new(one.Name), Description: new(one.Description)}
		if len(one.Arguments) > 0 {
			parameters, err := json.Marshal(map[string]any{"type": "object", "properties": one.Arguments, "required": one.Required()})
			if err != nil {
				return nil, err
			}
			function.Parameters = json.RawMessage(parameters)
		}
		converted[i] = interactions.NewTool(function)
	}
	return converted, nil
}
