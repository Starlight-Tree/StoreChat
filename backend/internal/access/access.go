// Package access は、ログインしている人が見られる店舗と、調べた質問を採用できるかを、context で運ぶ（docs/adr/0014-roles.md）。
// 店長の要求には受け口が Limit を付け、集計と予測は、SQL を実行する前に見る。付いていなければ本部で、絞らない。
package access

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// 役割（users.role の値）。
const (
	RoleHQ      = "hq"      // 本部
	RoleManager = "manager" // 店長
)

// Store は、店長の担当の店舗。
type Store struct {
	ID   int
	Name string
}

// ErrForbidden は、担当でない店舗や、本部だけが見られるものを求められたことを表す。
var ErrForbidden = errors.New("見られる範囲の外です")

type key struct{}

// Limit は、store だけを見られる context を返す。
func Limit(ctx context.Context, store Store) context.Context {
	return context.WithValue(ctx, key{}, store)
}

// Limited は、見られる店舗が限られていれば、その店舗を返す。
func Limited(ctx context.Context) (Store, bool) {
	store, ok := ctx.Value(key{}).(Store)
	return store, ok
}

// StoreID は、SQL に渡す店舗の番号。絞らないときは nil。
func StoreID(ctx context.Context) *int {
	if store, ok := Limited(ctx); ok {
		return &store.ID
	}
	return nil
}

// Reviewers は、調べた質問を採用できる人のメールアドレス（docs/adr/0075-adopted-queries.md）。
// Google では、だれでも本部として入れるので、役割とは別に決める。
type Reviewers map[string]bool

// ParseReviewers は、コンマで区切ったメールアドレスを読む。空なら、だれもいない。
func ParseReviewers(list string) (Reviewers, error) {
	reviewers := Reviewers{}
	for item := range strings.SplitSeq(list, ",") {
		email := strings.ToLower(strings.TrimSpace(item))
		if email == "" {
			continue
		}
		if !strings.Contains(email, "@") {
			return nil, fmt.Errorf("採用できる人の %d 番目が、メールアドレスではありません", len(reviewers)+1) // 値は、ログに出さない
		}
		reviewers[email] = true
	}
	return reviewers, nil
}

// Has は、email の人が採用できるか。
func (r Reviewers) Has(email string) bool { return r[strings.ToLower(email)] }

type reviewKey struct{}

// AllowReview は、調べた質問を採用できる context を返す。
func AllowReview(ctx context.Context) context.Context {
	return context.WithValue(ctx, reviewKey{}, true)
}

// CanReview は、調べた質問を採用できるか。
func CanReview(ctx context.Context) bool {
	allowed, _ := ctx.Value(reviewKey{}).(bool)
	return allowed
}
