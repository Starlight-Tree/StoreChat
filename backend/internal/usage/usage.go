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
const DefaultGuideAnswersPerDay = 200

// DefaultGuideAnswersOverallPerDay は、ガイドの答えの全員の合計の 1 日の回数の上限。非機能要件 N-17 の値（docs/adr/0030-open-google-login.md）。
const DefaultGuideAnswersOverallPerDay = 1000

// DefaultExplorationsPerDay は、用意した集計で答えられない質問を調べる回数の、全員の合計の 1 日の上限（docs/adr/0072-bigquery-fallback.md）。
const DefaultExplorationsPerDay = 30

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

// TotalsDays は、利用の合計で返す日数（今日を含む）。
const TotalsDays = 30

// Totals は、全員の合計の利用（docs/adr/0051-role-pages.md）。人ごとの値・メールアドレス・質問の文は持たない。
type Totals struct {
	Today Today
	Days  []Day // 古い日から、今日まで。TotalsDays 行
}

// Today は、今日の値と、その上限。
type Today struct {
	CostYen, CostLimitYen    float64 // AI の費用（円）
	GuideAnswers, GuideLimit int     // ガイドの答えの数
}

// Day は、日本時間の 1 日の合計。
type Day struct {
	Date         time.Time // その日の 0 時（日本時間）
	Users        int       // 使った人の数
	Answered     int       // 文章の質問のうち、答えた数
	Clarified    int       // 文章の質問のうち、聞き返しと案内の数
	Refused      int       // 文章の質問のうち、断った数
	Failed       int       // 文章の質問のうち、失敗した数
	GuideAnswers int       // ガイドの答えの数
	CostYen      float64   // AI の費用（円）
}

// ErrNoQuestion は、調べられる質問がないことを表す（ほかの人の質問・印の無い質問・もう調べた質問も同じ）。
var ErrNoQuestion = errors.New("調べられる質問がありません")

// MaxAdopted は、採用できる SQL の数（docs/adr/0075-adopted-queries.md）。
const MaxAdopted = 50

// ErrTooManyAdopted は、採用した SQL が MaxAdopted 件あることを表す。
var ErrTooManyAdopted = errors.New("採用した SQL が多すぎます")

// Review は、調べた質問を、人が見たかどうか。
type Review string

const (
	ReviewPending  Review = "pending"  // まだ見ていない
	ReviewAdopted  Review = "adopted"  // 採用した
	ReviewRejected Review = "rejected" // 使わない
)

// Exploration は、調べて答えた質問。Reply は、API の返事の JSON（採用したあとは、その result だけ）。聞いた人は持たない。
type Exploration struct {
	ID         int64
	Question   string
	ExploredAt time.Time
	Reply      []byte
	Review     Review
}

// AdoptedQuery は、人が確かめて採用した、質問と SQL の組。SQL の期間の日付は、入れ替えられる欄（@period_start・@period_end）。
type AdoptedQuery struct {
	ID       int64
	Question string
	SQL      string
}

// ErrNoAnswer は、会話に、求めた番号の答えがないことを表す（ほかの人の会話も同じ）。
var ErrNoAnswer = errors.New("その答えがありません")

// Answer は、会話に残った、結果のある答え（docs/adr/0059-a3-report.md）。Reply は API の返事の JSON、Author は本人の表示名。
type Answer struct {
	Question string
	AskedAt  time.Time
	Reply    []byte
	Author   string
}

// Exchange は、質問と、そのときに返した答え（API の返事の JSON）。
// Steps は、ガイドで会話に出した質問の文と選んだものの組（JSON）。ガイドの答えだけにあり、なければ nil。
type Exchange struct {
	Question string
	AskedAt  time.Time
	Reply    []byte
	Steps    []byte
}
