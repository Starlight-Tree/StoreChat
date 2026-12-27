package chat

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"storechat/internal/access"
	"storechat/internal/usage"
)

// 用意した集計で答えられない質問は、調べる AI が SQL を書いて調べる（docs/adr/0072-bigquery-fallback.md）。
// 質問には、いったん断りを返す（AnswerIn）。調べられる印の付いた断りだけを、画面が続けて調べに出す（Explore）。

const exploredMessage = "確かめていない答えです。用意した集計に無いので、AI が SQL を書いて調べました。"

// exploreTimeout は、調べる AI を待つ上限。画面のサーバーが API を待つ 55 秒より短くする。
const exploreTimeout = 45 * time.Second

// ExploreMaxRows は、調べた表の行の上限。
const ExploreMaxRows = 200

// 調べる AI が、SQL の結果に必ず入れる、期間の列の名前
const (
	periodStart = "period_start"
	periodEnd   = "period_end"
)

// 行ごとに期間が違う表に残す、期間の列の名前
const (
	rowPeriodStart = "期間の初め"
	rowPeriodEnd   = "期間の終わり"
)

// ErrNotExplored は、調べられなかったことを表す（失敗・時間切れ・上限・答えにできない表・そろわない数字）。先に返した断りを、そのまま使う。
var ErrNotExplored = errors.New("調べられませんでした")

// Explorer は、質問に合う SQL を書いて流し、その表を返す（調べる AI）。examples は、人が確かめた SQL の見本。合えば、そのまま流す。
type Explorer interface {
	Explore(ctx context.Context, question string, data DataPeriod, examples []usage.AdoptedQuery) (Explored, error)
}

// Explorations は、調べる回数の上限を確かめ、調べた質問を記録する。
type Explorations interface {
	// OfferExploration は、logID の断った質問に、調べられる印を付ける。
	OfferExploration(ctx context.Context, logID int64) error
	// BeginExploration は、userID の conversation の、印の付いた質問を調べ始めたことを残し、質問の文を返す。
	// 印の付いた質問がなければ usage.ErrNoQuestion、今日の上限なら usage.ErrLimitReached。
	BeginExploration(ctx context.Context, userID int, conversation string, logID int64) (question string, err error)
	// FinishExploration は、logID の質問を答えたことにし、計算の条件（JSON）を書き足す。
	FinishExploration(ctx context.Context, logID int64, basis []byte) error
}

// ColumnKind は、調べた表の列の値の種類。
type ColumnKind string

const (
	TextColumn    ColumnKind = "text"
	NumberColumn  ColumnKind = "number"
	BooleanColumn ColumnKind = "boolean"
)

// ExploredColumn は、調べた表の列。
type ExploredColumn struct {
	Name string
	Kind ColumnKind
}

// Explored は、調べる AI が返した表と、その SQL。値は文字で、なければ空。
type Explored struct {
	SQL       string
	Columns   []ExploredColumn
	Rows      [][]string
	ExampleID int64 // そのまま流れた見本の番号。AI が SQL を書いたときは 0
}

// Exploration は、調べた答え。VerifiedQuestion がなければ、人は確かめていない。
type Exploration struct {
	From, To  time.Time // 集計に使った期間
	Columns   []ExploredColumn
	Rows      [][]string // ExploreMaxRows 行まで
	Truncated bool       // 行の上限で切ったか
	SQL       string

	VerifiedQuestion string // 確かめ済みのとき、採用したときの質問の文（docs/adr/0075-adopted-queries.md）
}

// notPrepared は、用意していない集計の断り。調べる AI に渡せる。
func notPrepared() Reply {
	reply := unsupported()
	reply.beyond = true
	return reply
}

// forecasting は、予測の道具か。予測は、調べる AI に作らせない。
func forecasting(decision Decision) bool {
	return decision.Tool == ToolForecast || decision.Tool == ToolAccuracy
}

// offer は、断った質問に、調べられる印を付ける。付けたら true。本部の、用意した集計で答えられない質問だけに付ける。
func (s *Service) offer(ctx context.Context, logID int64, reply Reply) bool {
	if _, limited := access.Limited(ctx); limited || !reply.beyond || s.explorer == nil || s.explorations == nil || logID == 0 {
		return false
	}
	if err := s.explorations.OfferExploration(context.WithoutCancel(ctx), logID); err != nil {
		slog.ErrorContext(ctx, "調べられる印を付けられません", "error", err)
		return false
	}
	return true
}

// Explore は、userID の conversation の、調べられる印の付いた断り（logID）を調べて答える。店長は access.ErrForbidden。
// 印の付いた質問がなければ usage.ErrNoQuestion、調べられなければ ErrNotExplored を返す。
func (s *Service) Explore(ctx context.Context, userID int, conversation string, logID int64) (Reply, error) {
	if _, limited := access.Limited(ctx); limited {
		return Reply{}, access.ErrForbidden
	}
	if s.explorer == nil || s.explorations == nil {
		return Reply{}, usage.ErrNoQuestion
	}
	question, err := s.explorations.BeginExploration(ctx, userID, conversation, logID)
	if errors.Is(err, usage.ErrLimitReached) {
		return Reply{}, fmt.Errorf("%w: %w", ErrNotExplored, err)
	}
	if err != nil {
		return Reply{}, err
	}
	first, last, err := s.sales.DataPeriod(ctx)
	if err != nil {
		return Reply{}, err
	}
	data := DataPeriod{First: first, Last: last}

	var examples []usage.AdoptedQuery
	if s.adoptions != nil {
		if examples, err = s.adoptions.Adopted(ctx); err != nil {
			return Reply{}, fmt.Errorf("%w: %w", ErrNotExplored, err)
		}
	}

	waiting, cancel := context.WithTimeout(ctx, exploreTimeout)
	defer cancel()
	exploration, err := s.exploreTwice(waiting, question, data, examples)
	if err != nil {
		return Reply{}, fmt.Errorf("%w: %w", ErrNotExplored, err)
	}

	reply := Reply{Outcome: Answered, Message: exploredMessage, Report: exploration, LogID: logID}
	if exploration.VerifiedQuestion != "" {
		reply.Message = verifiedMessage
	}
	basis, err := s.basis(ctx, reply)
	if err != nil {
		slog.ErrorContext(ctx, "計算の条件を作れません", "error", err)
		basis = lostBasis
	}
	// 利用者が待つのをやめても、記録する
	if err := s.explorations.FinishExploration(context.WithoutCancel(ctx), logID, basis); err != nil {
		return Reply{}, err
	}
	return reply, nil
}

// answer は、調べた表を答えの形にする。集計した期間が分からない表と、データの期間に重ならない表（予測など）は、答えにしない。
func (e Explored) answer(data DataPeriod) (Exploration, error) {
	start := slices.IndexFunc(e.Columns, func(c ExploredColumn) bool { return c.Name == periodStart })
	end := slices.IndexFunc(e.Columns, func(c ExploredColumn) bool { return c.Name == periodEnd })
	switch {
	case strings.TrimSpace(e.SQL) == "":
		return Exploration{}, errors.New("SQL がありません")
	case len(e.Rows) == 0:
		return Exploration{}, errors.New("結果の行がありません")
	case start < 0 || end < 0:
		return Exploration{}, errors.New("期間の列がありません")
	case len(e.Columns) < 3:
		return Exploration{}, errors.New("期間のほかに列がありません")
	}

	out := Exploration{SQL: e.SQL, Columns: slices.Clone(e.Columns)}
	same := true // どの行も同じ期間か
	for _, row := range e.Rows {
		if len(row) != len(e.Columns) {
			return Exploration{}, errors.New("行の値の数が、列の数と違います")
		}
		from, errFrom := time.Parse(time.DateOnly, row[start])
		to, errTo := time.Parse(time.DateOnly, row[end])
		if errFrom != nil || errTo != nil || to.Before(from) {
			return Exploration{}, fmt.Errorf("期間を読めません: %q 〜 %q", row[start], row[end])
		}
		if out.From.IsZero() || from.Before(out.From) {
			out.From = from
		}
		if to.After(out.To) {
			out.To = to
		}
		same = same && row[start] == e.Rows[0][start] && row[end] == e.Rows[0][end]
	}
	if out.From.After(data.Last) || out.To.Before(data.First) {
		return Exploration{}, fmt.Errorf("データの期間の外です: %s", span(out.From, out.To))
	}

	rows := e.Rows
	if len(rows) > ExploreMaxRows {
		rows, out.Truncated = rows[:ExploreMaxRows], true
	}
	if !same {
		// 年どうしの比べなど。どの行がどの期間かを、表で読めるようにする
		out.Columns[start].Name, out.Columns[end].Name = rowPeriodStart, rowPeriodEnd
		out.Rows = rows
		return out, nil
	}
	period := func(i int) bool { return i == start || i == end }
	out.Columns = without(e.Columns, period)
	out.Rows = make([][]string, len(rows))
	for i, row := range rows {
		out.Rows[i] = without(row, period)
	}
	return out, nil
}

// without は、drop が当てはまる番号の値を外したもの。
func without[T any](values []T, drop func(i int) bool) []T {
	kept := make([]T, 0, len(values))
	for i, value := range values {
		if !drop(i) {
			kept = append(kept, value)
		}
	}
	return kept
}

// explorationConditions は、調べた答えの「どう計算した？」。
func explorationConditions(e Exploration) []Condition {
	how := []Condition{{"調べ方", "用意した集計に無いので、AI が SQL を書いて調べた（人は確かめていない）"}}
	if e.VerifiedQuestion != "" {
		how = []Condition{{"調べ方", "用意した集計に無いので、人が確かめた SQL で調べた"}, {"確かめた質問", e.VerifiedQuestion}}
	}
	return append(how, Condition{"期間", span(e.From, e.To)}, Condition{"確かめ方", "2 回調べて、数字がそろった"})
}
