// Package usage は、利用の上限と、AI の費用の規則、会話の履歴の型。
// 質問の記録と上限の確認（DB）は、子の usage/postgres にある（docs/adr/0009-usage-limits.md）。
package usage

import (
	"errors"
	"strings"
	"time"
)

// ErrLimitReached は、今日の利用の上限に達したことを表す。
var ErrLimitReached = errors.New("利用の上限に達しました")

// Limits は、1 日の上限。
type Limits struct {
	QuestionsPerDay int     // 1 人の回数
	YenPerDay       float64 // 全員の AI の費用の合計（円）
}

// DefaultLimits は、非機能要件 N-04 の値。
func DefaultLimits() Limits { return Limits{QuestionsPerDay: 100, YenPerDay: 300} }

// DefaultGuideAnswersPerDay は、ガイドの答えの 1 人 1 日の回数の上限。非機能要件 N-15 の値（docs/adr/0028-guide-daily-limit.md）。
const DefaultGuideAnswersPerDay = 100

// DefaultGuideAnswersOverallPerDay は、ガイドの答えの全員の合計の 1 日の回数の上限。非機能要件 N-17 の値（docs/adr/0030-open-google-login.md）。
const DefaultGuideAnswersOverallPerDay = 500

// Tokens は、AI を 1 回呼んで使ったトークンの数。
type Tokens struct {
	Model         string
	Input, Output int
	Unknown       bool // 呼び出しが失敗して、使った量が分からない
}

type price struct{ input, output float64 } // 100 万トークンあたりの米ドル

var prices = map[string]price{
	"claude-opus-5-5":   {4, 20},
	"claude-opus-4-8":   {5, 25}, // 安全の判定で断られたときの代わり
	"claude-sonnet-5-5": {2, 10},
	"claude-sonnet-5":   {2, 10},
	"claude-haiku-5-5":  {0.10, 0.50},
}

// 料金を知らないモデルは、高い方の料金で数える（少なく数えない）
var unknownPrice = price{8, 40}

const yenPerDollar = 160

// CostYen は、tokens の料金を円で返す。Gemini は手元の無料枠だけで使うので、0 円（docs/adr/0036-gemini-local.md）。
func CostYen(tokens Tokens) float64 {
	if strings.HasPrefix(tokens.Model, "gemini-") {
		return 0
	}
	p, ok := prices[tokens.Model]
	if !ok {
		p = unknownPrice
	}
	return (float64(tokens.Input)*p.input + float64(tokens.Output)*p.output) / 1_000_000 * yenPerDollar
}

// ConversationSummary は、一覧に出す会話。
type ConversationSummary struct {
	ID          string
	Title       string // 最初の質問
	LastAskedAt time.Time
}

// Exchange は、質問と、そのときに返した答え（API の返事の JSON）。
// Steps は、ガイドで会話に出した質問の文と選んだものの組（JSON）。ガイドの答えだけにあり、なければ nil。
type Exchange struct {
	Question string
	AskedAt  time.Time
	Reply    []byte
	Steps    []byte
}
