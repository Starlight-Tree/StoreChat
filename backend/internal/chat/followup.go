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
	// その前から聞き返しが続いていれば、それまでの質問の文
	Earlier string `json:"earlier,omitempty"`
}

// choose は、AI に道具を選ばせる。直前があり、AI が受け取れるときだけ、直前も渡す。
func (s *Service) choose(ctx context.Context, question string, data DataPeriod, previous *Previous) (decision Decision, tokens Tokens, err error) {
	ctx, span := startChoose(ctx)
	defer func() { endChoose(span, decision, tokens, err) }()
	if follow, ok := s.ai.(FollowUpAI); ok && previous != nil {
		return follow.ChooseFollowUp(ctx, question, data, previous)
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
		clarified: stored.Clarified || stored.Asked != "", asked: stored.Asked, thread: strings.TrimSpace(stored.Earlier + "\n" + question)}
}

// rememberDecision は、答えと聞き返しのときだけ、AI が選んだ集計を残す。
// 断り・「どう計算した？」・AI を呼ばなかった答えには残さない（続きの質問に渡さない）。
// 聞き返しが続いているときは、それまでの質問の文も残す。
func (s *Service) rememberDecision(ctx context.Context, id int64, previous *Previous, reply Reply, decision Decision) {
	if s.decisions == nil || id == 0 {
		return
	}
	if reply.Outcome != Answered && reply.Outcome != Clarify {
		return
	}
	if decision.Tool == "" || decision.Tool == ToolExplain || decision.Tool == ToolRefuse {
		return
	}
	stored := storedDecision{Tool: decision.Tool, Input: decision.Input, Clarified: reply.Outcome == Clarify, Asked: reply.asked}
	if stored.Clarified && previous != nil && previous.clarified {
		stored.Earlier = previous.thread
	}
	raw, err := json.Marshal(stored)
	if err != nil {
		slog.ErrorContext(ctx, "AI が選んだ集計を残せません", "error", err)
		return
	}
	if err := s.decisions.RememberDecision(ctx, id, raw); err != nil {
		slog.ErrorContext(ctx, "AI が選んだ集計を残せません", "error", err)
	}
}
