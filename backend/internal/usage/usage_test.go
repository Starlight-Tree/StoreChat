package usage_test

import (
	"testing"

	"storechat/internal/usage"
)

// T-211: Gemini（手元の無料枠）のモデルは、費用を 0 円で数える。ほかの知らないモデルは、今までどおり高い方で数える（docs/adr/0036-gemini-local.md）
func TestGeminiModelsCostNothing(t *testing.T) {
	tokens := usage.Tokens{Model: "gemini-3.8-flash", Input: 1_000_000, Output: 1_000_000}
	if got := usage.CostYen(tokens); got != 0 {
		t.Errorf("Gemini の費用 = %v 円", got)
	}
	tokens.Model = "some-new-model"
	if got := usage.CostYen(tokens); got != (8+40)*160 {
		t.Errorf("知らないモデルの費用 = %v 円", got)
	}
}
