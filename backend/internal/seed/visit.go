package seed

import (
	"math"
	"slices"
	"sort"
	"time"
)

// 会員と来店

type regular struct {
	id         int
	registered time.Time
	weight     float64 // 来る回数の多さ
}

// 会員。よく来る人と、たまに来る人がいる。行く店は、1 人に 1 つ
func (g *generator) makeMembers() {
	g.regulars = make([][]regular, len(storeSpecs))
	span := len(g.data.Days)
	for id := 1; id <= g.config.Members; id++ {
		// 8 割はデータの期間より前に登録している
		registered := g.config.From.AddDate(0, 0, -1-g.rng.IntN(730))
		if g.rng.Float64() < 0.2 {
			registered = g.config.From.AddDate(0, 0, g.rng.IntN(span))
		}
		store := g.rng.IntN(len(storeSpecs))
		u := g.rng.Float64()
		g.regulars[store] = append(g.regulars[store], regular{id, registered, 0.2 + float64(u*u*u*5)})
		g.data.Members = append(g.data.Members, Member{ID: id, RegisteredOn: registered})
	}

	g.registered = make([]int, len(storeSpecs))
	g.cumulative = make([][]float64, len(storeSpecs))
	for s, list := range g.regulars {
		slices.SortStableFunc(list, func(a, b regular) int { return a.registered.Compare(b.registered) })
		total := 0.0
		for _, member := range list {
			total += member.weight
			g.cumulative[s] = append(g.cumulative[s], total)
		}
	}
}

func (g *generator) makeVisits() {
	g.data.Visits = make([]Visit, 0, int(float64(len(g.data.StoreDays))*320*memberShare))
	for _, row := range g.data.StoreDays {
		g.addVisits(row, 0)
	}
}

// addVisits は、店舗の 1 日の客数から、会員の来店の行を足す。番号は、lastID と、もう足した行の次から。日付の順に呼ぶ。
func (g *generator) addVisits(row StoreDay, lastID int) {
	s := row.StoreID - 1
	for g.registered[s] < len(g.regulars[s]) && !g.regulars[s][g.registered[s]].registered.After(row.Date) {
		g.registered[s]++
	}
	if g.registered[s] == 0 {
		return
	}
	visits := int(float64(float64(row.Customers)*memberShare) + g.rng.Float64())
	eligible := g.cumulative[s][:g.registered[s]]
	for range visits {
		at := sort.SearchFloat64s(eligible, float64(g.rng.Float64()*eligible[len(eligible)-1]))
		at = min(at, len(eligible)-1)
		g.data.Visits = append(g.data.Visits, Visit{
			ID: lastID + len(g.data.Visits) + 1, MemberID: g.regulars[s][at].id, Date: row.Date, StoreID: row.StoreID,
			Amount: int(math.Round(float64(storeSpecs[s].spend * g.between(0.4, 1.6)))),
		})
	}
}
