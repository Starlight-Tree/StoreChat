// Package identity は、Identity Platform（Google と、メール・パスワード）のログインを確かめる（docs/adr/0029-identity-platform-login.md）。
// 結果の型とエラーは、親の auth にある。
package identity

import (
	"context"
	"fmt"
	"strings"
	"time"

	fbauth "firebase.google.com/go/v4/auth"

	"storechat/internal/auth"
)

// セッション Cookie を作ってよい、ログインしてからの長さ。長く前にログインした ID トークンでは、作らない（Google の勧め。MixSim の ADR-0002 と同じ）。
const maxAuthAge = 5 * time.Minute

// signInOf は、Identity Platform の sign_in_provider claim を、users.sign_in の値に変える。知らない方法は ok=false。
func signInOf(provider string) (string, bool) {
	switch provider {
	case "google.com":
		return auth.SignInGoogle, true
	case "password":
		return auth.SignInPassword, true
	default:
		return "", false
	}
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
func (p *Platform) Verify(ctx context.Context, idToken string) (auth.Identity, error) {
	token, err := p.client.VerifyIDToken(ctx, idToken)
	if err != nil {
		return auth.Identity{}, auth.ErrInvalidCredentials
	}
	return decide(token, p.now())
}

// decide は、VerifyIDToken が通った後の決まり（docs/adr/0029-identity-platform-login.md）を確かめる。
// エミュレーターが無くても試せるように、Verify から分けている。
func decide(token *fbauth.Token, now time.Time) (auth.Identity, error) {
	identity, ok := identityOf(token, now, maxAuthAge)
	if !ok {
		return auth.Identity{}, auth.ErrInvalidCredentials
	}
	return identity, nil
}

// sessionOf は、VerifySessionCookie が通った後の決まりを確かめる。
// 同じ Identity Platform を使う別のアプリ（MixSim）の Cookie も、署名は通る。未確認のメールや、期限の長い Cookie を、ここで断る。
// Cookie はログインから maxAuthAge まで作れるので、期限はその分だけ延ばして見る。
func sessionOf(token *fbauth.Token, now time.Time) (auth.Identity, error) {
	identity, ok := identityOf(token, now, auth.SessionLifetime+maxAuthAge)
	if !ok {
		return auth.Identity{}, auth.ErrInvalidToken
	}
	return identity, nil
}

// identityOf は、署名を確かめたトークンから、人を取り出す。入り方を知らない・メールが未確認・ログインが maxAge より前なら ok=false。
func identityOf(token *fbauth.Token, now time.Time, maxAge time.Duration) (auth.Identity, bool) {
	signIn, ok := signInOf(token.Firebase.SignInProvider)
	if !ok {
		return auth.Identity{}, false
	}
	email, _ := token.Claims["email"].(string)
	if email == "" {
		return auth.Identity{}, false
	}
	if verified, _ := token.Claims["email_verified"].(bool); !verified {
		return auth.Identity{}, false
	}
	if now.Sub(time.Unix(token.AuthTime, 0)) > maxAge {
		return auth.Identity{}, false
	}
	return auth.Identity{Email: strings.ToLower(email), SignIn: signIn}, true
}

// SessionCookie は、確かめた ID トークンから、SessionLifetime の間だけ有効なセッション Cookie の値を作る。
func (p *Platform) SessionCookie(ctx context.Context, idToken string) (string, time.Time, error) {
	expiresAt := p.now().Add(auth.SessionLifetime)
	cookie, err := p.client.SessionCookie(ctx, idToken, auth.SessionLifetime)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("セッション Cookie を作れません: %w", err)
	}
	return cookie, expiresAt, nil
}

// VerifyCookie は、セッション Cookie の値から、ログインした人を返す。残りの決まり（ログインの方法・メールの確認済み・期限）は sessionOf が確かめる。
// 失効の確認はしない（要求のたびに Identity Platform への問い合わせが増えるため。docs/adr/0029-identity-platform-login.md の引き換え）。
func (p *Platform) VerifyCookie(ctx context.Context, cookie string) (auth.Identity, error) {
	token, err := p.client.VerifySessionCookie(ctx, cookie)
	if err != nil {
		return auth.Identity{}, auth.ErrInvalidToken
	}
	return sessionOf(token, p.now())
}
