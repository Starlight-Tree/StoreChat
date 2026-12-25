package pdf

import (
	"math"

	"github.com/signintech/gopdf"

	"storechat/internal/chat"
)

// グラフ（折れ線と横棒）。値は呼び出し側が決めたものをそのまま描き、ここでは目盛りと座標だけを作る。

// niceStep は、幅 span を 4 つほどに区切る、きりのよい間隔（1・2・2.5・5 の 10 のべき乗倍）。
func niceStep(span float64) float64 {
	if span <= 0 {
		return 1
	}
	raw := span / 4
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, n := range []float64{1, 2, 2.5, 5} {
		if raw/mag <= n {
			return n * mag
		}
	}
	return 10 * mag
}

// valueRange は、グラフの値の範囲（0 を含める）と目盛りの間隔。
func valueRange(c chat.PaperChart) (low, high, step float64) {
	for _, s := range c.Series {
		for _, v := range s.Values {
			if v != nil {
				low, high = math.Min(low, *v), math.Max(high, *v)
			}
		}
	}
	if high == low { // すべて 0 か、値がない。0 の幅で割らないように、目盛り 1 つ分の幅を取る
		return 0, 1, 1
	}
	step = niceStep(high - low)
	return math.Floor(low/step+1e-9) * step, math.Ceil(high/step-1e-9) * step, step
}

// chart は、グラフと凡例を描く。高さを返す。
func (p *pen) chart(c chat.PaperChart, x, y, w float64) float64 {
	top := y
	if c.Title != "" {
		y += p.subheading(c.Title, x, y) + 0.6*p.k
	}
	switch c.Type {
	case chat.ChartBar:
		y += p.bars(c, x, y, w)
	default:
		y += p.lines(c, x, y, w)
	}
	y += p.legend(c, x, y)
	return y - top
}

// lines は、折れ線（横は Labels の並び）。
func (p *pen) lines(c chat.PaperChart, x, y, w float64) float64 {
	low, high, step := valueRange(c)
	p.font(false, 6.5)
	var tickW float64
	for v := low; v <= high+step/2; v += step {
		tickW = math.Max(tickW, p.width(number(v)))
	}
	chartH := 50.0 * p.k
	left, right, upTop, bottom := tickW+2.4*p.k, 2.0*p.k, 4.2*p.k, 7.0*p.k
	px, py := x+left, y+upTop
	pw, ph := w-left-right, chartH-upTop-bottom
	n := len(c.Labels)
	sx := func(i int) float64 {
		if n <= 1 {
			return px + pw/2
		}
		return px + pw*float64(i)/float64(n-1)
	}
	sy := func(v float64) float64 { return py + ph*(1-(v-low)/(high-low)) }

	if c.Unit != "" {
		p.text("（"+c.Unit+"）", x, y+mm(p.size)*0.95, colMuted, "left")
	}
	for v := low; v <= high+step/2; v += step {
		p.rule(px, sy(v), px+pw, sy(v), colGrid, 0.15)
		p.text(number(v), px-1.2*p.k, sy(v)+mm(p.size)*0.33, colMuted, "right")
	}
	p.rule(px, py+ph, px+pw, py+ph, colAxis, 0.25)
	// 横の目盛りの文字は、前に置いた文字と重ならないものだけ置く（最後の文字は、重なるなら手前を消さずに飛ばす）。
	// 文字は目盛りの中央に置き、描く範囲からはみ出す分は内側へ寄せる
	placedRight := math.Inf(-1)
	for i, l := range c.Labels {
		lw := p.width(l)
		left := math.Min(math.Max(sx(i)-lw/2, px), px+pw-lw)
		if left < placedRight+1.8*p.k {
			continue
		}
		p.rule(sx(i), py+ph, sx(i), py+ph+0.9*p.k, colAxis, 0.25)
		p.text(l, left, py+ph+mm(p.size)*1.55+0.6, colMuted, "left")
		placedRight = left + lw
	}
	for si, s := range c.Series {
		color := seriesColors[si%len(seriesColors)]
		var prev *gopdf.Point
		for i, v := range s.Values {
			if v == nil || i >= n {
				prev = nil
				continue
			}
			pt := gopdf.Point{X: sx(i), Y: sy(*v)}
			if prev != nil {
				if s.Dashed {
					p.dashed(prev.X, prev.Y, pt.X, pt.Y, color, 0.5)
				} else {
					p.rule(prev.X, prev.Y, pt.X, pt.Y, color, 0.5)
				}
			}
			if n <= 31 {
				p.dot(pt.X, pt.Y, 0.55*p.k, &color, nil, 0)
			}
			prev = &pt
		}
	}
	return chartH + 1.2*p.k
}

// bars は、横棒（縦に Labels の名前）。系列が 2 つ以上なら、名前ごとに細い棒を並べる。
func (p *pen) bars(c chat.PaperChart, x, y, w float64) float64 {
	low, high, step := valueRange(c)
	p.font(false, 7)
	var nameW float64
	for _, l := range c.Labels {
		nameW = math.Max(nameW, p.width(l))
	}
	nameW = math.Min(nameW+1.5*p.k, w*0.38)
	var valueW float64
	for _, s := range c.Series {
		for _, v := range s.Values {
			if v != nil {
				valueW = math.Max(valueW, p.width(number(*v)))
			}
		}
	}
	px, pw := x+nameW, w-nameW-valueW-2.2*p.k
	sx := func(v float64) float64 { return px + pw*(v-low)/(high-low) }
	series := max(len(c.Series), 1)
	barH := 2.6 * p.k
	rowH := float64(series)*barH + 1.6*p.k
	top := y + 3.4*p.k
	if c.Unit != "" {
		p.font(false, 6.5)
		p.text("（"+c.Unit+"）", px+pw, y+mm(p.size)*0.95, colMuted, "right")
	}
	plotH := rowH * float64(len(c.Labels))
	p.font(false, 6.5)
	for v := low; v <= high+step/2; v += step {
		p.rule(sx(v), top, sx(v), top+plotH, colGrid, 0.15)
		p.text(number(v), sx(v), top+plotH+mm(p.size)*1.45+0.4, colMuted, "center")
	}
	p.rule(sx(0), top, sx(0), top+plotH, colAxis, 0.25)
	for i, l := range c.Labels {
		ry := top + float64(i)*rowH + 0.8*p.k
		p.font(false, 7)
		name := l
		for p.width(name) > nameW-1.2*p.k && len([]rune(name)) > 1 {
			name = string([]rune(name)[:len([]rune(name))-2]) + "…"
		}
		p.text(name, x, p.baseline(ry, float64(series)*barH), colText, "left")
		for si, s := range c.Series {
			if i >= len(s.Values) || s.Values[i] == nil {
				continue
			}
			v := *s.Values[i]
			color := seriesColors[si%len(seriesColors)]
			x0, x1 := sx(math.Min(0, v)), sx(math.Max(0, v))
			by := ry + float64(si)*barH
			if s.Dashed {
				p.box(x0, by+0.3*p.k, x1-x0, barH-0.6*p.k, nil, &color, 0.35)
			} else {
				p.box(x0, by+0.3*p.k, x1-x0, barH-0.6*p.k, &color, nil, 0)
			}
			p.font(false, 6.5)
			p.text(number(v), x1+0.8*p.k, p.baseline(by, barH), colBody, "left")
		}
	}
	return 3.4*p.k + plotH + 5.0*p.k
}

// legend は、系列が 2 つ以上のときの凡例。高さを返す。
func (p *pen) legend(c chat.PaperChart, x, y float64) float64 {
	if len(c.Series) < 2 {
		return 0
	}
	p.font(false, 6.8)
	lx := x
	for si, s := range c.Series {
		color := seriesColors[si%len(seriesColors)]
		cy := y + 1.6*p.k
		if s.Dashed {
			p.dashed(lx, cy, lx+4.4*p.k, cy, color, 0.5)
		} else {
			p.rule(lx, cy, lx+4.4*p.k, cy, color, 0.7)
		}
		p.text(s.Name, lx+5.6*p.k, p.baseline(y, 3.2*p.k), colBody, "left")
		lx += 5.6*p.k + p.width(s.Name) + 3.5*p.k
	}
	return 4.4 * p.k
}
