// Package access は、ログインしている人が見られる店舗を、context で運ぶ（docs/adr/0014-roles.md）。
// 店長の要求には受け口が Limit を付け、集計と予測は、SQL を実行する前に見る。付いていなければ本部で、絞らない。
package access

import (
	"context"
	"errors"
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
