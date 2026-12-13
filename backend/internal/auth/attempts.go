package auth

import (
	"sync"
	"time"
)

// 全体で、attemptWindow の間に defaultOverall 回まで。SetOverallLimit で替えられる（docs/adr/0025-login-global-limit.md）
const (
	attemptWindow  = time.Minute
	defaultOverall = 60
)

// Attempts は、ログインの試行の数を、API 全体で数える。数はメモリにだけ持つ。
// メールアドレスごとの上限（ADR-0010）は、docs/adr/0029-identity-platform-login.md で無くなった。
type Attempts struct {
	now func() time.Time

	mu           sync.Mutex
	overall      []time.Time
	overallLimit int
}

// NewAttempts は、空の記録を作る。now は、今の時刻を返す関数。
func NewAttempts(now func() time.Time) *Attempts {
	return &Attempts{now: now, overallLimit: defaultOverall}
}

// SetOverallLimit は、全体の上限（attemptWindow の間の回数）を替える。使い始める前に呼ぶ。1 未満の値は、無視する。
func (a *Attempts) SetOverallLimit(n int) {
	if n < 1 {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.overallLimit = n
}

// AllowOverall は、API 全体で、もう 1 回試してよいかを返し、よければ 1 回と数える。
// Identity Platform への問い合わせの前に呼ぶ。
func (a *Attempts) AllowOverall() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	kept := within(a.overall, now)
	if len(kept) >= a.overallLimit {
		a.overall = kept
		return false
	}
	a.overall = append(kept, now)
	return true
}

func within(times []time.Time, now time.Time) []time.Time {
	for i, at := range times {
		if now.Sub(at) <= attemptWindow {
			return times[i:]
		}
	}
	return nil
}
