package chat

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"

	"storechat/internal/preference"
)

// Decisions は、会話ごとに、AI が選んだ集計を覚える（docs/adr/0027-follow-up-context.md）。Memory を持つ記録が兼ねる。
type Decisions interface {
	// RememberDecision は、logID の質問に、AI が選んだ集計（JSON）を書き足す。
	RememberDecision(ctx context.Context, logID int64, decision []byte) error
	// RecallDecision は、userID の conversation の会話の、いちばん新しい質問の文と、その集計を返す。
	// いちばん新しい質問に集計がなければ（断り・ガイドなど）、decision は nil。
	RecallDecision(ctx context.Context, userID int, conversation string) (question string, decision []byte, err error)
}

// 残す集計の形
type storedDecision struct {
	Tool  string          `json:"tool"`
	Input json.RawMessage `json:"input"`
	// 聞き返したことと、答えを覚えられるときの種類（docs/adr/0077-remembered-answers.md）
	Clarified bool            `json:"clarified,omitempty"`
	Asked     preference.Kind `json:"asked,omitempty"`
	// それまでの質問から引き継いだ名指し（docs/adr/0021-named-filter.md）
	Earlier string `json:"earlier,omitempty"`
}

// SameTarget は、名指しのある前の話の続きかを、AI が答える引数。相手を替えたか広げたかは、アプリが見る（kept）。直前に名指しがあるときだけ、道具に付ける。
const SameTarget = "same_target"

// splitTarget は、引数から SameTarget を取り出す。答えがなければ、続きとみなす（断りすぎる方へ倒す）。
func (d Decision) splitTarget() Decision {
	d.sameTarget = true
	var input map[string]json.RawMessage
	if json.Unmarshal(d.Input, &input) != nil {
		return d // 読めない引数は、実行するときに断る
	}
	raw, ok := input[SameTarget]
	if !ok {
		return d
	}
	if json.Unmarshal(raw, &d.sameTarget) != nil {
		d.sameTarget = true
	}
	delete(input, SameTarget)
	if rest, err := json.Marshal(input); err == nil {
		d.Input = rest
	}
	return d
}

// choose は、AI に道具を選ばせる。直前があり、AI が受け取れるときだけ、直前も渡す。
func (s *Service) choose(ctx context.Context, question string, data DataPeriod, previous *Previous) (decision Decision, tokens Tokens, err error) {
	ctx, span := startChoose(ctx)
	defer func() { endChoose(span, decision, tokens, err) }()
	if follow, ok := s.ai.(FollowUpAI); ok && previous != nil {
		decision, tokens, err = follow.ChooseFollowUp(ctx, question, data, previous)
		if len(previous.Named) > 0 {
			decision = decision.splitTarget()
		}
		return decision, tokens, err
	}
	return s.ai.Choose(ctx, question, data)
}

// recallPrevious は、同じ会話の直前の質問と集計を返す。会話の番号がないとき、直前が断りやガイドのとき、
// 読めないときは nil（続きでない質問として読む）。
func (s *Service) recallPrevious(ctx context.Context, who asker) *Previous {
	if s.decisions == nil || who.conversation == "" {
		return nil
	}
	question, raw, err := s.decisions.RecallDecision(ctx, who.userID, who.conversation)
	if err != nil {
		slog.ErrorContext(ctx, "直前の集計を読めません", "error", err)
		return nil
	}
	if raw == nil {
		return nil
	}
	var stored storedDecision
	if json.Unmarshal(raw, &stored) != nil || stored.Tool == "" || len(stored.Input) == 0 {
		return nil
	}
	// Clarified を残す前の記録は、Asked だけを持つ
	return &Previous{Question: question, Decision: Decision{Tool: stored.Tool, Input: stored.Input},
		clarified: stored.Clarified || stored.Asked != "", asked: stored.Asked, earlier: stored.Earlier}
}

// rememberDecision は、答えと聞き返しのときだけ、AI が選んだ集計を残す。
// 断り・「どう計算した？」・AI を呼ばなかった答えには残さない（続きの質問に渡さない）。
// 前の質問から引き継いだ名指しも残す。
func (s *Service) rememberDecision(ctx context.Context, id int64, reply Reply, decision Decision) {
	if s.decisions == nil || id == 0 {
		return
	}
	if reply.Outcome != Answered && reply.Outcome != Clarify {
		return
	}
	if decision.Tool == "" || decision.Tool == ToolExplain || decision.Tool == ToolRefuse {
		return
	}
	raw, err := json.Marshal(storedDecision{Tool: decision.Tool, Input: decision.Input,
		Clarified: reply.Outcome == Clarify, Asked: reply.asked, Earlier: strings.Join(reply.kept, "\n")})
	if err != nil {
		slog.ErrorContext(ctx, "AI が選んだ集計を残せません", "error", err)
		return
	}
	if err := s.decisions.RememberDecision(ctx, id, raw); err != nil {
		slog.ErrorContext(ctx, "AI が選んだ集計を残せません", "error", err)
	}
}
