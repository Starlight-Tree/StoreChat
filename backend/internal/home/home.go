// Package home は、最初の画面のまとめ（docs/adr/0068-home-briefing.md）。追っている指標の名前と決まり。
// その人ごとに覚えるのは、子の home/postgres。入口は home/http。
package home

import "slices"

// Metrics は、最初の画面で追える指標の名前。売上・客数・客単価・欠品のリスク・欠品率・リピート率。
var Metrics = []string{"sales", "customers", "spend", "risk", "stockout", "repeat"}

// DefaultMetrics は、覚えていない人の指標。初めの 4 つ。
var DefaultMetrics = []string{"sales", "customers", "spend", "risk"}

// MaxMetrics は、追える指標の数の上限。
const MaxMetrics = 4

// Valid は、指標の並びを覚えてよいか。1〜4 個で、知っている名前だけ、重複がないこと。
func Valid(metrics []string) bool {
	if len(metrics) < 1 || len(metrics) > MaxMetrics {
		return false
	}
	for i, name := range metrics {
		if !slices.Contains(Metrics, name) || slices.Contains(metrics[:i], name) {
			return false
		}
	}
	return true
}
