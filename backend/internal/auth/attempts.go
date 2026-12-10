package auth

import (
	"strings"
	"sync"
	"time"
)

// 同じメールアドレスで、attemptWindow の間に maxAttempts 回まで（docs/adr/0010-publishing.md）
const (
	maxAttempts   = 10
	attemptWindow = time.Minute
)

// Attempts は、ログインの失敗の回数を、メールアドレスごとに数える。数はメモリにだけ持つ。
type Attempts struct {
	now func() time.Time

	mu      sync.Mutex
	recent  map[string][]time.Time
	sweptAt time.Time
}

// NewAttempts は、空の記録を作る。now は、今の時刻を返す関数。
func NewAttempts(now func() time.Time) *Attempts {
	return &Attempts{now: now, recent: map[string][]time.Time{}}
}

// Allow は、もう 1 回試してよいかを返し、よければ 1 回と数える。成功したら Succeeded を呼ぶ。
// 先に数えるので、同時に何回送られても、上限を超えない。
func (a *Attempts) Allow(email string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	a.sweep(now)

	key := strings.ToLower(email)
	kept := within(a.recent[key], now)
	if len(kept) >= maxAttempts {
		a.recent[key] = kept
		return false
	}
	a.recent[key] = append(kept, now)
	return true
}

// Succeeded は、ログインに成功したメールアドレスの数を戻す。
func (a *Attempts) Succeeded(email string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.recent, strings.ToLower(email))
}

// 古い記録が溜まり続けないように、ときどき捨てる
func (a *Attempts) sweep(now time.Time) {
	if now.Sub(a.sweptAt) < attemptWindow {
		return
	}
	a.sweptAt = now
	for key, times := range a.recent {
		if len(within(times, now)) == 0 {
			delete(a.recent, key)
		}
	}
}

func within(times []time.Time, now time.Time) []time.Time {
	for i, at := range times {
		if now.Sub(at) <= attemptWindow {
			return times[i:]
		}
	}
	return nil
}
