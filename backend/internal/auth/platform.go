// Package auth は、ログインを確かめる（docs/adr/0029-identity-platform-login.md。docs/adr/0007-authentication.md を置き換えた）。
package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	fbauth "firebase.google.com/go/v4/auth"
)

// SessionLifetime は、セッション Cookie の期限（docs/adr/0029-identity-platform-login.md。ADR-0007 と同じ長さ）。
const SessionLifetime = 8 * time.Hour

// セッション Cookie を作ってよい、ログインしてからの長さ。長く前にログインした ID トークンでは、作らない（Google の勧め。MixSim の ADR-0002 と同じ）。
const maxAuthAge = 5 * time.Minute

// 入り方（docs/design.md の users.sign_in）
const (
	SignInGoogle   = "google"
	SignInPassword = "password"
)

// ErrInvalidCredentials は、ログインできないことを表す。理由は区別しない（docs/adr/0029-identity-platform-login.md）。
var ErrInvalidCredentials = errors.New("ログインできません")

// ErrInvalidToken は、セッション Cookie が通らないことを表す。理由は区別しない。
var ErrInvalidToken = errors.New("トークンが正しくありません")

// signInOf は、Identity Platform の sign_in_provider claim を、users.sign_in の値に変える。知らない方法は ok=false。
func signInOf(provider string) (string, bool) {
	switch provider {
	case "google.com":
		return SignInGoogle, true
	case "password":
		return SignInPassword, true
	default:
		return "", false
	}
}

// Identity は、確かめた ID トークンから取り出した人。
type Identity struct {
	Email  string // 小文字にそろえたもの
	SignIn string // SignInGoogle か SignInPassword
}

// Platform は、Identity Platform（Google と、メール・パスワード）のログインを確かめる。
type Platform struct {
	client *fbauth.Client
	now    func() time.Time
}

// NewPlatform は、Admin SDK の Auth クライアントを使う。now は、今の時刻を返す関数。
func NewPlatform(client *fbauth.Client, now func() time.Time) *Platform {
	return &Platform{client: client, now: now}
}

// Verify は、ブラウザーから届いた ID トークンを確かめ、Identity を返す。
// 署名・発行元・対象・期限は VerifyIDToken が確かめる。残り（ログインの方法・メールの確認済み・つい先ほどのログイン）は decide が確かめる。
func (p *Platform) Verify(ctx context.Context, idToken string) (Identity, error) {
	token, err := p.client.VerifyIDToken(ctx, idToken)
	if err != nil {
		return Identity{}, ErrInvalidCredentials
	}
	return decide(token, p.now())
}

// decide は、VerifyIDToken が通った後の決まり（docs/adr/0029-identity-platform-login.md）を確かめる。
// エミュレーターが無くても試せるように、Verify から分けている。
func decide(token *fbauth.Token, now time.Time) (Identity, error) {
	signIn, ok := signInOf(token.Firebase.SignInProvider)
	if !ok {
		return Identity{}, ErrInvalidCredentials
	}
	email, _ := token.Claims["email"].(string)
	if email == "" {
		return Identity{}, ErrInvalidCredentials
	}
	if verified, _ := token.Claims["email_verified"].(bool); !verified {
		return Identity{}, ErrInvalidCredentials
	}
	if now.Sub(time.Unix(token.AuthTime, 0)) > maxAuthAge {
		return Identity{}, ErrInvalidCredentials
	}
	return Identity{Email: strings.ToLower(email), SignIn: signIn}, nil
}

// SessionCookie は、確かめた ID トークンから、SessionLifetime の間だけ有効なセッション Cookie の値を作る。
func (p *Platform) SessionCookie(ctx context.Context, idToken string) (string, time.Time, error) {
	expiresAt := p.now().Add(SessionLifetime)
	cookie, err := p.client.SessionCookie(ctx, idToken, SessionLifetime)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("セッション Cookie を作れません: %w", err)
	}
	return cookie, expiresAt, nil
}

// VerifyCookie は、セッション Cookie の値から、ログインした人のメールアドレスを返す（小文字にそろえたもの）。
// 失効の確認はしない（要求のたびに Identity Platform への問い合わせが増えるため。docs/adr/0029-identity-platform-login.md の引き換え）。
func (p *Platform) VerifyCookie(ctx context.Context, cookie string) (string, error) {
	token, err := p.client.VerifySessionCookie(ctx, cookie)
	if err != nil {
		return "", ErrInvalidToken
	}
	email, _ := token.Claims["email"].(string)
	if email == "" {
		return "", ErrInvalidToken
	}
	return strings.ToLower(email), nil
}
