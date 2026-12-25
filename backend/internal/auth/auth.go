// Package auth は、ログインの結果の型・エラー・セッションの期限・入り方の値と、ログイン試行の数え方。
// ログインを確かめるのは子の auth/identity（Identity Platform）、ユーザーの DB は子の auth/postgres
// （docs/adr/0029-identity-platform-login.md。docs/adr/0007-authentication.md を置き換えた）。
package auth

import (
	"errors"
	"time"
)

// SessionLifetime は、セッション Cookie の期限（docs/adr/0029-identity-platform-login.md。ADR-0007 と同じ長さ）。
const SessionLifetime = 8 * time.Hour

// 入り方（docs/design.md の users.sign_in）
const (
	SignInGoogle   = "google"
	SignInPassword = "password"
)

// ErrInvalidCredentials は、ログインできないことを表す。理由は区別しない（docs/adr/0029-identity-platform-login.md）。
var ErrInvalidCredentials = errors.New("ログインできません")

// ErrInvalidToken は、セッション Cookie が通らないことを表す。理由は区別しない。
var ErrInvalidToken = errors.New("トークンが正しくありません")

// ErrDisplayNameLocked は、表示名を変えられないアカウント（Google で入った人以外）を表す（docs/adr/0049-display-name.md）。
var ErrDisplayNameLocked = errors.New("このアカウントの表示名は、変えられません")

// ErrUnknownUser は、ユーザーがいないことを表す。
var ErrUnknownUser = errors.New("ユーザーがいません")

// Identity は、確かめた ID トークンかセッション Cookie から取り出した人。
type Identity struct {
	Email  string // 小文字にそろえたもの
	SignIn string // SignInGoogle か SignInPassword
}
