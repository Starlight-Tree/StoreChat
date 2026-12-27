package access_test

import (
	"context"
	"testing"

	"storechat/internal/access"
)

// T-592: 採用できる人は、設定に並べたメールアドレスだけ。大文字と小文字、前後の空白は問わない。空なら、だれもいない（docs/adr/0075-adopted-queries.md）
func TestReviewersAreTheListedAddresses(t *testing.T) {
	reviewers, err := access.ParseReviewers(" Boss@example.com, second@example.com ,")
	if err != nil {
		t.Fatal(err)
	}
	for email, want := range map[string]bool{"boss@example.com": true, "BOSS@example.com": true, "second@example.com": true,
		"other@example.com": false, "boss@example.com.evil": false, "": false} {
		if reviewers.Has(email) != want {
			t.Errorf("%q: %v のはず", email, want)
		}
	}
	nobody, err := access.ParseReviewers("")
	if err != nil || nobody.Has("") || nobody.Has("boss@example.com") {
		t.Errorf("空なら、だれもいないはず: %v %v", nobody, err)
	}
	if _, err := access.ParseReviewers("boss"); err == nil {
		t.Error("メールアドレスでない値は、エラーのはず")
	}
}

// T-592: 印を付けていない要求は、採用できない
func TestReviewIsOffByDefault(t *testing.T) {
	ctx := context.Background()
	if access.CanReview(ctx) || !access.CanReview(access.AllowReview(ctx)) {
		t.Error("印を付けたときだけ、採用できるはず")
	}
}
