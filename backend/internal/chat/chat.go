// Package chat は、文章の質問に答える。AI は使う集計を選ぶだけで、返答の文と数字は、ここで作る
// （docs/adr/0008-chat-model.md）。
package chat

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"storechat/internal/access"
	"storechat/internal/analytics"
	"storechat/internal/preference"
	"storechat/internal/usage"
)

// Outcome は、答えの種類（openapi.yaml の ChatOutcome）。
type Outcome string

const (
	Answered          Outcome = "answered"
	Clarify           Outcome = "clarify"
	Guided            Outcome = "guided"
	RefusedNoData     Outcome = "refused_no_data"
	RefusedOutOfScope Outcome = "refused_out_of_scope"
	RefusedInvalid    Outcome = "refused_invalid"
	RefusedLimit      Outcome = "refused_limit"
)

// Reply は、質問への答え。答えたときは、Result（売上の集計）か Report（ほかの結果）のどちらかが入る。
type Reply struct {
	Outcome Outcome
	Message string
	Result  *analytics.Result
	// analytics の Ranking・InventoryReport・StockoutReport・SpendReport・RepeatReport・EventReport・SalesChange・StockoutRiskReport か、
	// forecast の Forecast・Summary か、Calculation か、Exploration のどれか
	Report  any
	Store   *access.Store // 質問で言われて、結果を絞った 1 店舗（docs/adr/0084-verified-questions.md）。絞っていなければ nil。店長の担当の店舗は、入れなくてよい
	Note    string        // 商品を聞き返さずに決めたときの、決め方の 1 行
	Choices *Choices      // 商品の候補（docs/adr/0071-product-sales.md）。なければ nil
	kept    []string      // 前の質問から引き継いだ名指し。次の質問にも引き継ぐ（docs/adr/0021-named-filter.md）
	LogID   int64         // 質問の記録の番号。記録していなければ 0

	Preferences []UsedPreference // この答えで覚えた設定と、使った設定（docs/adr/0077-remembered-answers.md）
	asked       preference.Kind  // 聞き返したとき、答えを覚えられるなら、その種類

	CanExplore bool // 断ったが、続けて調べられる（Explore。docs/adr/0072-bigquery-fallback.md）
	beyond     bool // 用意した集計では答えられない質問の断りか
}

// Decision は、AI が選んだ道具と引数。中身はまだ確かめていない。Tool が空なら、何も選ばなかった。
type Decision struct {
	Tool  string
	Input json.RawMessage

	sameTarget bool // 名指しのある前の話の続きか（Previous.Named があるときだけ、AI が答える）
	verified   bool // AI でなく、確かめ済みの質問の登録で決めた（docs/adr/0084-verified-questions.md）
}

// Previous は、同じ会話の直前の質問と、そのとき AI が選んだ集計（docs/adr/0027-follow-up-context.md）。
type Previous struct {
	Question string
	Decision Decision
	// 直前の質問が名指しした相手の名前。あれば、今の質問がその話の続きかを、AI に答えさせる（ToolsFor）
	Named []string

	// 直前が聞き返しか。聞き返しなら、答えを覚えられるときの種類。AI には渡さない
	clarified bool
	asked     preference.Kind
	earlier   string             // それまでの質問から引き継いだ名指し
	targets   []analytics.Entity // 直前の質問と earlier が名指しした相手
}

// Tokens は、AI を 1 回呼んで使ったトークンの数。
type Tokens = usage.Tokens

// DataPeriod は、データがある期間。
type DataPeriod struct {
	First, Last time.Time
}

// AI は、質問を読んで、道具を 1 つ選ぶ。
type AI interface {
	Choose(ctx context.Context, question string, data DataPeriod) (Decision, Tokens, error)
}

// FollowUpAI は、続きの質問のために、直前の質問と集計も受け取れる AI。
// AI がこれを持たなければ、直前は渡さず、続きでない質問として読む。
type FollowUpAI interface {
	ChooseFollowUp(ctx context.Context, question string, data DataPeriod, previous *Previous) (Decision, Tokens, error)
}

// Sales は、お店のデータを集計する。
type Sales interface {
	Total(ctx context.Context, query analytics.Query) (analytics.Result, error)
	Rank(ctx context.Context, query analytics.RankingQuery) (analytics.Ranking, error)
	Inventory(ctx context.Context, month *time.Time) (analytics.InventoryReport, error)
	Stockouts(ctx context.Context, month *time.Time) (analytics.StockoutReport, error)
	Spend(ctx context.Context, month *time.Time) (analytics.SpendReport, error)
	Repeat(ctx context.Context, month *time.Time) (analytics.RepeatReport, error)
	DataPeriod(ctx context.Context) (first, last time.Time, err error)
	UpdatedOn(ctx context.Context) (time.Time, error)
	Find(ctx context.Context, name string) ([]analytics.Entity, error)
	Stores(ctx context.Context) ([]analytics.Entity, error)
	Named(ctx context.Context) ([]analytics.Entity, error)
	Products(ctx context.Context) ([]analytics.CatalogProduct, error)
	// Outlook と ReorderPoints は、A3 のレポートの中の欄に使う（docs/adr/0059-a3-report.md）
	Outlook(ctx context.Context, store *int) (analytics.OutlookReport, error)
	ReorderPoints(ctx context.Context, store *int) (analytics.ReorderReport, error)
	EventDeadlines(ctx context.Context, store *int) (analytics.EventReport, error)
	SalesChange(ctx context.Context, query analytics.ChangeQuery) (analytics.SalesChange, error)
	StockoutRisks(ctx context.Context, store *int) (analytics.StockoutRiskReport, error)
}

// Usage は、利用の上限を確かめ、質問を記録する。
type Usage interface {
	Begin(ctx context.Context, userID int, question string) (int64, error)
	Finish(ctx context.Context, id int64, outcome string, tokens Tokens) error
	// CheckGuide は、今日のガイドの答えが上限（ADR-0028）に達していれば、ErrLimitReached を返す。記録はしない
	CheckGuide(ctx context.Context, userID int) error
	// RecordGuide は、ガイドの答えを記録する。文章の質問の上限には数えない。
	// ガイドの上限に達していれば、記録せずに ErrLimitReached を返す
	RecordGuide(ctx context.Context, userID int, question, outcome string) (int64, error)
	// Answer は、userID の会話で、結果のある答えを古い順に数えた n 番目（1 から）。なければ usage.ErrNoAnswer
	Answer(ctx context.Context, userID int, conversation string, n int) (usage.Answer, error)
	// AnswerByID は、userID の会話の、番号が id の、結果のある答えを返す。なければ usage.ErrNoAnswer。
	AnswerByID(ctx context.Context, userID int, conversation string, id int64) (usage.Answer, error)
	// RecordReport は、A3 のレポートを作ったことを残す。ガイドの回数に数え、上限なら記録せずに ErrLimitReached
	RecordReport(ctx context.Context, userID int, title string) (int64, error)
}

// ErrAIUnavailable は、AI を呼び出せなかったことを表す。
var ErrAIUnavailable = errors.New("AI を呼び出せません")
