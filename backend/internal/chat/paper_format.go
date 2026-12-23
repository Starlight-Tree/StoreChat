package chat

import (
	"math"
	"strconv"
	"strings"
)

/* ---------- 数の書き方（画面の frontend/lib/format.ts と同じ） ---------- */

func value(v float64) *float64 { return &v }

func optional(v *int64) *float64 {
	if v == nil {
		return nil
	}
	return value(float64(*v))
}

func absolute(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// amount は、桁を区切った整数（8900 → "8,900"）。
func amount(v int64) string {
	digits := strconv.FormatInt(absolute(v), 10)
	var b strings.Builder
	if v < 0 {
		b.WriteByte('-')
	}
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func yen(v int64) string { return amount(v) + " 円" }

// signed は、増減の整数（"+3,900"・"-1,200"・"±0"）。
func signed(v int64) string {
	switch {
	case v > 0:
		return "+" + amount(v)
	case v < 0:
		return amount(v)
	}
	return "±0"
}

func signedYen(v int64) string { return signed(v) + " 円" }

func rounded(v float64) string { return amount(int64(math.Round(v))) }

func signedRounded(v float64) string { return signed(int64(math.Round(v))) }

func optionalRounded(v *float64) string {
	if v == nil {
		return "—"
	}
	return rounded(*v)
}

func decimal(v float64, digits int) string { return strconv.FormatFloat(v, 'f', digits, 64) }

func optionalDecimal(v *float64, digits int) string {
	if v == nil {
		return "—"
	}
	return decimal(*v, digits)
}

// percent は、比（1.05 → "105.0%"）。
func percent(v float64, digits int) string { return decimal(v*100, digits) + "%" }

func optionalPercent(v *float64) string {
	if v == nil {
		return "—"
	}
	return percent(*v, 1)
}

// signedPoints は、割合の差（0.012 → "+1.2 ポイント"）。
func signedPoints(v float64) string {
	text := decimal(math.Abs(v)*100, 1)
	switch {
	case text == "0.0":
		return "±0.0 ポイント"
	case v > 0:
		return "+" + text + " ポイント"
	}
	return "-" + text + " ポイント"
}

// growth は、増減の比（1.026 → "+2.6%"、0.98 → "-2.0%"、丸めて 0 なら "±0.0%"）。
func growth(ratio float64) string {
	change := (ratio - 1) * 100
	digits := decimal(math.Abs(change), 1)
	switch {
	case digits == "0.0":
		return "±0.0%"
	case change > 0:
		return "+" + digits + "%"
	}
	return "-" + digits + "%"
}

// againstLastYear は、「前年より 3.9% 増」の形（ADR-0044 の要点と同じ）。
func againstLastYear(ratio float64) string {
	text := growth(ratio)
	if strings.HasPrefix(text, "±") {
		return "前年と同じ（" + text + "）"
	}
	direction := "増"
	if strings.HasPrefix(text, "-") {
		direction = "減"
	}
	return "前年より " + text[1:] + " " + direction
}
