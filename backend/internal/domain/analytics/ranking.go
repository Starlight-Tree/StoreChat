package analytics

import (
	"fmt"
	"time"
)

// MaxRankingSize は、上位・下位に並べる商品の数の上限（openapi.yaml の n）。
const MaxRankingSize = 50

// RankingQuery は、売れ筋と死に筋の指定。From と To は、両方指定するか、両方省く（データの最終日の月）。
type RankingQuery struct {
	N        int
	From, To *time.Time
}

// Validate は、指定が仕様に合うかを確かめる。
func (q RankingQuery) Validate() error {
	if q.N < 1 || q.N > MaxRankingSize {
		return fmt.Errorf("%w: 件数は 1〜%d です", ErrInvalidQuery, MaxRankingSize)
	}
	return checkPeriod(q.From, q.To)
}

// RankedProduct は、ランキングの 1 件。
type RankedProduct struct {
	ProductID   int
	ProductName string
	SalesAmount int64 // 円
}

// Ranking は、売上の上位（多い順）と下位（少ない順）。
type Ranking struct {
	From, To    time.Time
	Top, Bottom []RankedProduct
}
