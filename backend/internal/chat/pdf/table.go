package pdf

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"storechat/internal/chat"
)

// 表（罫線で囲んだマスの並び）。

type gcell struct {
	t     string
	bold  bool
	fill  *rgb
	right bool
	span  int
	color rgb
}

// grid は、マスの並びを (x, y) から描き、高さ（mm）を返す。widths は列の幅。
func (p *pen) grid(x, y float64, widths []float64, rows [][]gcell) float64 {
	top := y
	for _, row := range rows {
		lines := make([][]string, len(row))
		col := 0
		var rowH float64
		for i, c := range row {
			w := spanWidth(widths, col, c.span)
			p.font(c.bold, bodyPt)
			lines[i] = p.wrap(c.t, w-2*p.padX())
			rowH = math.Max(rowH, float64(len(lines[i]))*p.lineH())
			col += max(c.span, 1)
		}
		rowH += 2 * p.padY()
		col = 0
		cx := x
		for i, c := range row {
			w := spanWidth(widths, col, c.span)
			fill := c.fill
			if fill == nil {
				fill = &colWhite
			}
			p.box(cx, y, w, rowH, fill, &colRule, 0.2)
			p.font(c.bold, bodyPt)
			lh := p.lineH()
			ty := y + (rowH-float64(len(lines[i]))*lh)/2
			color := c.color
			if color == (rgb{}) {
				color = colText
			}
			for _, line := range lines[i] {
				at, align := cx+p.padX(), "left"
				if c.right {
					at, align = cx+w-p.padX(), "right"
				}
				p.text(line, at, p.baseline(ty, lh), color, align)
				ty += lh
			}
			cx += w
			col += max(c.span, 1)
		}
		y += rowH
	}
	return y - top
}

func spanWidth(widths []float64, col, span int) float64 {
	var w float64
	for j := 0; j < max(span, 1) && col+j < len(widths); j++ {
		w += widths[col+j]
	}
	return w
}

// columnWidths は、表の列の幅と、見出しの文字を返す。値は折り返さない。折り返すのは、文字の列のうち値のいちばん長い 1 列（flex。商品の名前など）だけ。
// 足りるときは、余りを flex に足す。足りないときは、まず、ほかの列の見出しを 2 段に分け（headSplit。縮められる幅の大きい列から）、
// 次に flex を縮める（見出しが 1 行に収まる幅か、全角 8 文字まで）。それでも足りなければ、全体を縮め、squeezed にする（choose が大きさを下げる）。
func (p *pen) columnWidths(t chat.PaperTable, total float64) ([]float64, []string) {
	n := len(t.Columns)
	if n == 0 {
		return nil, nil
	}
	pad := 2*p.padX() + 0.6
	natural := make([]float64, n) // 見出しを 1 行で描き、値も折り返さない幅
	least := make([]float64, n)   // 見出しを 2 段に分け、値は折り返さない幅
	heads := make([]string, n)
	flex := -1
	for i, c := range t.Columns {
		heads[i] = c.Label
		p.font(true, bodyPt)
		head := p.width(c.Label)
		short := head
		if split, ok := p.headSplit(c.Label); ok {
			heads[i] = split
			short = 0
			for _, line := range strings.Split(split, "\n") {
				short = math.Max(short, p.width(line))
			}
		}
		p.font(false, bodyPt)
		var body float64
		for _, row := range t.Rows {
			if i < len(row) {
				body = math.Max(body, p.width(row[i]))
			}
		}
		natural[i], least[i] = math.Max(head, body)+pad, math.Max(short, body)+pad
		if !c.Numeric && (flex < 0 || natural[i] > natural[flex]) {
			flex = i
		}
	}
	if flex < 0 {
		flex = 0
	}
	p.font(true, bodyPt)
	head := p.width(t.Columns[flex].Label) + pad
	p.font(false, bodyPt)
	least[flex] = math.Max(head, math.Min(natural[flex], p.width(strings.Repeat("あ", 8))+pad))
	split := slices.Clone(heads)
	copy(heads, labels(t))

	widths := slices.Clone(natural)
	var sum float64
	for _, w := range widths {
		sum += w
	}
	const eps = 1e-9
	var order []int
	for i := range n {
		if i != flex && least[i] < natural[i] {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(natural[b]-least[b], natural[a]-least[a]) })
	for _, i := range order {
		if sum <= total+eps {
			break
		}
		sum -= widths[i] - least[i]
		widths[i] = least[i]
		heads[i] = split[i]
	}
	if sum > total+eps {
		cut := math.Min(sum-total, widths[flex]-least[flex])
		widths[flex] -= cut
		sum -= cut
	}
	if sum <= total+eps {
		widths[flex] += total - sum
		return widths, heads
	}
	for i := range widths {
		widths[i] *= total / sum
	}
	p.squeezed = true
	return widths, heads
}

func labels(t chat.PaperTable) []string {
	out := make([]string, len(t.Columns))
	for i, c := range t.Columns {
		out[i] = c.Label
	}
	return out
}

// headSplit は、見出しを 2 段に分けた文字（間に \n）。分けてよいのは、「の」の後と、最後の単位（「（円）」）の前。
// 長いほうの段がいちばん短くなる所で分ける。分けられる所がなければ、ok が false。太字の大きさを選んでから呼ぶ。
func (p *pen) headSplit(label string) (string, bool) {
	runes := []rune(label)
	unit := -1
	if strings.HasSuffix(label, "）") {
		unit = len([]rune(label[:max(strings.LastIndex(label, "（"), 0)]))
	}
	best, bestW := "", math.Inf(1)
	for i := 1; i < len(runes); i++ {
		if runes[i-1] != 'の' && i != unit {
			continue
		}
		first, second := string(runes[:i]), string(runes[i:])
		if w := math.Max(p.width(first), p.width(second)); w < bestW {
			best, bestW = first+"\n"+second, w
		}
	}
	return best, best != ""
}

// table は、表（見出しの行と本体）と、下の注を描く。高さを返す。
func (p *pen) table(t chat.PaperTable, x, y, w float64) float64 {
	if len(t.Columns) == 0 {
		return p.note(t.Note, x, y, w)
	}
	widths, labels := p.columnWidths(t, w)
	head := make([]gcell, len(t.Columns))
	for i, c := range t.Columns {
		head[i] = gcell{t: labels[i], bold: true, fill: &colHead, right: c.Numeric, color: colBody}
	}
	rows := [][]gcell{head}
	for _, row := range t.Rows {
		cells := make([]gcell, len(t.Columns))
		for i, c := range t.Columns {
			if i < len(row) {
				cells[i] = gcell{t: row[i], right: c.Numeric}
			}
		}
		rows = append(rows, cells)
	}
	h := p.grid(x, y, widths, rows)
	if t.Note != "" {
		h += 1.4 * p.k
		h += p.note(t.Note, x, y+h, w)
	}
	return h
}

// facts は、項目と値の 2 列の表。高さを返す。
func (p *pen) facts(facts []chat.PaperFact, x, y, w float64) float64 {
	if len(facts) == 0 {
		return 0
	}
	p.font(true, bodyPt)
	var term float64
	for _, f := range facts {
		term = math.Max(term, p.width(f.Term))
	}
	term += 2*p.padX() + 0.6
	rows := make([][]gcell, 0, len(facts))
	for _, f := range facts {
		rows = append(rows, []gcell{{t: f.Term, bold: true, fill: &colHead, color: colBody}, {t: f.Text}})
	}
	return p.grid(x, y, []float64{math.Min(term, w*0.45), w - math.Min(term, w*0.45)}, rows)
}

// section は、中の欄のまとまり（見出し・項目と値・表・注）。高さを返す。
func (p *pen) section(s chat.PaperSection, x, y, w float64) float64 {
	top := y
	if s.Title != "" {
		y += p.subheading(s.Title, x, y) + 0.8*p.k
	}
	if len(s.Facts) > 0 {
		y += p.facts(s.Facts, x, y, w) + 1.6*p.k
	}
	if len(s.Table.Columns) > 0 || s.Table.Note != "" {
		y += p.table(s.Table, x, y, w)
	}
	if s.Note != "" {
		y += 1.4 * p.k
		y += p.note(s.Note, x, y, w)
	}
	return y - top
}
