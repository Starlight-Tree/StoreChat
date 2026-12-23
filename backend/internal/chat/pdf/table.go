package pdf

import (
	"math"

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

// columnWidths は、表の列の幅。文字の幅に合わせ、余りは最初の文字の列に足し、足りないときはそこから縮める。
func (p *pen) columnWidths(t chat.PaperTable, total float64) []float64 {
	n := len(t.Columns)
	natural := make([]float64, n)
	head := make([]float64, n) // 見出しの字が 1 行に収まる幅
	flex := make([]bool, n)
	found := false
	for i, c := range t.Columns {
		p.font(true, bodyPt)
		w := p.width(c.Label)
		head[i] = w + 2*p.padX() + 0.6
		p.font(false, bodyPt)
		for _, row := range t.Rows {
			if i < len(row) {
				w = math.Max(w, p.width(row[i]))
			}
		}
		natural[i] = w + 2*p.padX() + 0.6
		if !c.Numeric && !found {
			flex[i], found = true, true
		}
	}
	if !found && n > 0 {
		flex[0] = true
	}
	widths := fitWidths(natural, flex, total)
	for i, w := range widths {
		if flex[i] && w < head[i]-1e-6 {
			p.squeezed = true
		}
	}
	return widths
}

// fitWidths は、自然な幅を、合計 total に合わせる。
func fitWidths(natural []float64, flex []bool, total float64) []float64 {
	out := append([]float64(nil), natural...)
	var sum, flexSum float64
	for i, w := range out {
		sum += w
		if flex[i] {
			flexSum += w
		}
	}
	if sum <= total {
		for i := range out {
			if flex[i] {
				out[i] += (total - sum) * natural[i] / flexSum
			}
		}
		return out
	}
	// 足りない分を、縮められる列（最低 16mm）から削る。それでも足りなければ、全体を縮める
	need := sum - total
	room := 0.0
	for i, w := range out {
		if flex[i] {
			room += math.Max(0, w-16)
		}
	}
	if room > 0 {
		cut := math.Min(need, room)
		for i, w := range out {
			if flex[i] {
				out[i] -= cut * math.Max(0, w-16) / room
			}
		}
		need -= cut
	}
	if need > 1e-9 {
		var s float64
		for _, w := range out {
			s += w
		}
		for i := range out {
			out[i] *= total / s
		}
	}
	return out
}

// table は、表（見出しの行と本体）と、下の注を描く。高さを返す。
func (p *pen) table(t chat.PaperTable, x, y, w float64) float64 {
	if len(t.Columns) == 0 {
		return p.note(t.Note, x, y, w)
	}
	head := make([]gcell, len(t.Columns))
	for i, c := range t.Columns {
		head[i] = gcell{t: c.Label, bold: true, fill: &colHead, right: c.Numeric, color: colBody}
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
	h := p.grid(x, y, p.columnWidths(t, w), rows)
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
