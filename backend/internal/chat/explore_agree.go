package chat

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sync/errgroup"

	"storechat/internal/usage"
)

// 調べる AI は、同じ質問でも毎回違う SQL を書き、まれに数字を間違える。2 回聞いて、数字がそろったときだけ答える
// （docs/adr/0074-explore-twice.md）。

// exploreTwice は、question を 2 つ同時に調べ、数字がそろったら、数字の少ないほうの表を返す。
// 片方でも答えにできないか、数字がそろわなければエラー。2 回とも同じ見本（examples）が使われたら、確かめ済みにする。
func (s *Service) exploreTwice(ctx context.Context, question string, data DataPeriod, examples []usage.AdoptedQuery) (Exploration, error) {
	var found [2]Explored
	var answers [2]Exploration
	group, asking := errgroup.WithContext(ctx)
	for i := range found {
		group.Go(func() (err error) {
			if found[i], err = s.explorer.Explore(asking, question, data, examples); err != nil {
				return err
			}
			// 何を調べたかを残す。答えにできなかったときに、原因を調べられるように
			slog.InfoContext(ctx, "調べた SQL", "sql", found[i].SQL, "rows", len(found[i].Rows), "example", found[i].ExampleID)
			if answers[i], err = found[i].answer(data); err == nil && !found[i].fitsPeriod(answers[i], data) {
				err = fmt.Errorf("月ごとの表を使う見本は、月の途中の期間に使えません: %s", span(answers[i].From, answers[i].To))
			}
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return Exploration{}, err
	}

	shown, err := 0, error(nil)
	if a, b := answers[0], answers[1]; !a.From.Equal(b.From) || !a.To.Equal(b.To) {
		err = fmt.Errorf("期間が違います: %s と %s", span(a.From, a.To), span(b.From, b.To))
	} else {
		shown, err = agree(ctx, found[0], found[1])
	}
	if err != nil {
		// 断りすぎていないかを、あとで数えられるようにする
		slog.WarnContext(ctx, "2 回調べた結果がそろいません", "reason", err.Error(), "sql_1", found[0].SQL, "sql_2", found[1].SQL)
		return Exploration{}, fmt.Errorf("2 回調べた結果がそろいません: %w", err)
	}
	answers[shown].VerifiedQuestion = verified(found, examples)
	return answers[shown], nil
}

// agree は、2 つの表の数字がそろうかを確かめ、数字の少ないほうの番号（0 か 1。同じなら 0）を返す。
// 少ないほうの数字は、どれも、もう一方の組になる行にある。呼び名と、行の並び順は比べない。
func agree(ctx context.Context, a, b Explored) (int, error) {
	if len(a.Rows) != len(b.Rows) {
		return 0, fmt.Errorf("行の数が違います: %d 行と %d 行", len(a.Rows), len(b.Rows))
	}
	few, many, shown := a.figures(), b.figures(), 0
	fits := func(i, j int) bool {
		x, y := few[i], many[j]
		return (len(x) == 0) == (len(y) == 0) && pairs(ctx, len(x), len(y), func(k, l int) bool { return x[k].same(y[l]) })
	}
	reason := errors.New("数字が違います")
	switch x, y := count(few), count(many); {
	case x == 0 && y == 0: // 商品の名前だけの表など
		left, right := a.texts(), b.texts()
		fits = func(i, j int) bool { return slices.Equal(left[i], right[j]) }
		reason = errors.New("文字が違います")
	case x > y:
		few, many, shown = many, few, 1
	}
	if !pairs(ctx, len(a.Rows), len(a.Rows), fits) {
		if ctx.Err() != nil {
			return 0, ctx.Err()
		}
		return 0, reason
	}
	return shown, nil
}

// figure は、表の中の数字。places は、小数点の後ろの桁の数。
type figure struct {
	value  float64
	places int
}

// 数字と見なす値。桁区切りと、後ろの単位は付いていてもよい
var figureCell = regexp.MustCompile(`^[¥￥]?(-?[\d,]+(?:\.(\d+))?([eE][+-]?\d+)?)\s*(?:円|%|％|人|回|件|個|日)?$`)

// parseFigure は、値を数字として読む。数字でなければ false。
func parseFigure(cell string) (figure, bool) {
	parts := figureCell.FindStringSubmatch(strings.TrimSpace(cell))
	if parts == nil {
		return figure{}, false
	}
	value, err := strconv.ParseFloat(strings.ReplaceAll(parts[1], ",", ""), 64)
	if err != nil {
		return figure{}, false
	}
	decimals := parts[2]
	if parts[3] != "" { // 4.7052017E7 など。指数を外した形で数える
		_, decimals, _ = strings.Cut(strconv.FormatFloat(value, 'f', -1, 64), ".")
	}
	return figure{value: value, places: len(decimals)}, true
}

// same は、桁の少ないほうに丸めて同じか。
func (f figure) same(other figure) bool {
	if f.places == 0 && other.places == 0 {
		return f.value == other.value
	}
	half := 0.5 * math.Pow10(-min(f.places, other.places))
	return math.Abs(f.value-other.value) <= half*(1+1e-6)
}

// figures は、行ごとの数字。
func (e Explored) figures() [][]figure {
	rows := make([][]figure, len(e.Rows))
	for i, row := range e.Rows {
		for _, cell := range row {
			if f, ok := parseFigure(cell); ok {
				rows[i] = append(rows[i], f)
			}
		}
	}
	return rows
}

// texts は、行ごとの、期間のほかの値。
func (e Explored) texts() [][]string {
	rows := make([][]string, len(e.Rows))
	for i, row := range e.Rows {
		rows[i] = without(row, func(c int) bool { return e.Columns[c].Name == periodStart || e.Columns[c].Name == periodEnd })
	}
	return rows
}

func count(rows [][]figure) int {
	n := 0
	for _, row := range rows {
		n += len(row)
	}
	return n
}

// pairs は、左の n 個のどれもが、fits の合う相手を、右の m 個から 1 つずつ持てるか。同じ相手は 2 度使わない。
// 先に組んだ相手は、ほかに合う相手があれば組み替える。ctx が切れたら false。
func pairs(ctx context.Context, n, m int, fits func(left, right int) bool) bool {
	owner := make([]int, m) // 右の相手（左の番号 + 1）。0 は空き
	tried := make([]int, m) // 右を最後に試した回
	var take func(left, round int) bool
	take = func(left, round int) bool {
		for k := range m {
			right := (left + k) % m // 並び順が同じことが多いので、同じ番号から試す
			if tried[right] == round || !fits(left, right) {
				continue
			}
			tried[right] = round
			if owner[right] == 0 || take(owner[right]-1, round) {
				owner[right] = left + 1
				return true
			}
		}
		return false
	}
	for left := range n {
		if ctx.Err() != nil || !take(left, left+1) {
			return false
		}
	}
	return true
}
