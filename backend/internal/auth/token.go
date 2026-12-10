package auth

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// TokenLifetime は、トークンの期限（ADR-0007）。
const TokenLifetime = 8 * time.Hour

const minKeyBytes = 32

// ErrInvalidToken は、トークンが通らないことを表す。理由は区別しない。
var ErrInvalidToken = errors.New("トークンが正しくありません")

// Tokens は、ログイン済みの証明（JWT。署名は HS256）を発行し、確かめる。
type Tokens struct {
	key []byte
	now func() time.Time
}

// NewTokens は、署名の鍵（32 バイト以上）と、今の時刻を返す関数を受け取る。
func NewTokens(key []byte, now func() time.Time) (*Tokens, error) {
	if len(key) < minKeyBytes {
		return nil, fmt.Errorf("署名の鍵は %d バイト以上にしてください", minKeyBytes)
	}
	return &Tokens{key: key, now: now}, nil
}

// Issue は、userID のトークンと、その期限を返す。
func (t *Tokens) Issue(userID int) (string, time.Time, error) {
	now := t.now().UTC().Truncate(time.Second)
	expiresAt := now.Add(TokenLifetime)
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Subject:   strconv.Itoa(userID),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(expiresAt),
	}).SignedString(t.key)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("トークンに署名できません: %w", err)
	}
	return token, expiresAt, nil
}

// Verify は、本物で期限内のトークンなら、そのユーザーを返す。
func (t *Tokens) Verify(token string) (int, error) {
	var claims jwt.RegisteredClaims
	_, err := jwt.ParseWithClaims(token, &claims,
		func(*jwt.Token) (any, error) { return t.key, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithExpirationRequired(),
		jwt.WithTimeFunc(t.now),
	)
	if err != nil {
		return 0, ErrInvalidToken
	}
	userID, err := strconv.Atoi(claims.Subject)
	if err != nil || userID <= 0 {
		return 0, ErrInvalidToken
	}
	return userID, nil
}
