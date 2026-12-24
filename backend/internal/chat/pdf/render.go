// Package pdf は、A3 のレポート（docs/adr/0059-a3-report.md）を、A3 横 1 枚の PDF にする。
//
// 値と文は chat.Paper のものをそのまま使い、ここでは計算しない（グラフの目盛りと座標だけを作る）。
// 日本語は、BIZ UDPGothic（SIL Open Font License 1.1。fonts/OFL.txt）を埋め込む。PDF には、使った文字だけが入る。
// 描く道具は、同じ作者の MixSim（backend/internal/reportpdf）と同じ作り。
package pdf

import (
	_ "embed"
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/signintech/gopdf"

	"storechat/internal/chat"
)

//go:embed fonts/BIZUDPGothic-Regular.ttf
var fontRegular []byte

//go:embed fonts/BIZUDPGothic-Bold.ttf
var fontBold []byte

// 紙（A3 横）の寸法と枠。単位は mm。
const (
	pageW   = 420.0
	pageH   = 297.0
	margin  = 12.0
	padding = 7.0
	gutter  = 7.0 // 列の間
	brand   = "StoreChat"
)

// 3 列の幅の割合（背景・現状／分析／対策・フォロー）
var shares = [3]float64{0.40, 0.32, 0.28}

// Printer は、chat.Paper を PDF にする（chat.PaperPrinter の実装）。
type Printer struct{}

// Print は、紙を A3 横 1 枚の PDF にする。
func (Printer) Print(paper chat.Paper) ([]byte, error) { return Render(paper) }

// Render は、紙を A3 横 1 枚の PDF にする（大きさの選び方は choose）。
func Render(paper chat.Paper) ([]byte, error) {
	got, err := choose(paper)
	if err != nil {
		return nil, err
	}
	out, err := got.pdf.GetBytesPdfReturnErr()
	if err != nil {
		return nil, err
	}
	if len(out) == 0 || !strings.HasPrefix(string(out[:5]), "%PDF-") {
		return nil, errors.New("PDF を作れませんでした")
	}
	return out, nil
}

// layout は、1 つの縮尺で描いた結果。PDF への書き出しは、選んだ 1 つだけ（Render）。
type layout struct {
	pdf           *gopdf.GoPdf
	scale         float64
	bottom, limit float64 // 本体の下端と、収める限界（mm）
	squeezed      bool    // 見出しか値が語の途中で折れる表がある（pen.squeezed）
}

// choose は、描く大きさを選ぶ。1.3 倍から 0.05 刻みで下げ、紙に収まり、表の見出しと値も語の途中で折れない最大の大きさで描く。
// 見出しのために下げるのは 1 倍まで。それでも折れるときは、紙に収まる最大の大きさで描く。下限は 0.7 倍。
func choose(paper chat.Paper) (layout, error) {
	var first *layout
	for step := 0; ; step++ {
		scale := 1.3 - 0.05*float64(step)
		got, err := draw(paper, scale)
		if err != nil {
			return layout{}, err
		}
		fits := got.bottom <= got.limit
		if fits && !got.squeezed {
			return got, nil
		}
		if fits && first == nil {
			first = &got
		}
		if (first != nil && step >= 6) || scale < 0.72 {
			if first != nil {
				return *first, nil
			}
			return got, nil
		}
	}
}

// newPen は、フォントを読み込んだ A3 横の白紙 1 枚と、縮尺 scale で描く pen を作る。
func newPen(scale float64) (*pen, error) {
	pdf := &gopdf.GoPdf{}
	pdf.Start(gopdf.Config{Unit: gopdf.UnitMM, PageSize: gopdf.Rect{W: pageW, H: pageH}})
	if err := pdf.AddTTFFontData(familyRegular, fontRegular); err != nil {
		return nil, fmt.Errorf("フォントを読めません: %w", err)
	}
	if err := pdf.AddTTFFontData(familyBold, fontBold); err != nil {
		return nil, fmt.Errorf("フォントを読めません: %w", err)
	}
	pdf.AddPage()
	return &pen{pdf: pdf, k: scale, widths: map[widthKey]float64{}}, nil
}

// bodyColumnWidth は、本体の 3 列（背景・現状／分析／対策・フォロー）の i 番目の幅（mm）。
func bodyColumnWidth(i int) float64 {
	inner := pageW - 2*margin - 2*padding - 2*gutter
	return inner * shares[i]
}

// draw は、縮尺 scale で 1 枚に描く。
func draw(paper chat.Paper, scale float64) (layout, error) {
	p, err := newPen(scale)
	if err != nil {
		return layout{}, err
	}
	pdf := p.pdf
	pdf.SetInfo(gopdf.PdfInfo{Title: paper.Title, Author: brand, Creator: brand, Producer: brand, CreationDate: paper.Created})

	frameX, frameY, frameW, frameH := margin, margin, pageW-2*margin, pageH-2*margin
	p.box(frameX, frameY, frameW, frameH, nil, &colRuleStrong, 0.3)
	x := frameX + padding
	w := frameW - 2*padding
	y := frameY + padding

	// 下の帯の高さ（根拠の文の行数で決まる。縮尺によらず同じ大きさの字で描く）
	foot := footer(p, paper, w)
	limit := frameY + frameH - padding - foot - 3

	// 上の帯: 題と太い下線、条件の表（項目と値を 3 組ずつ）
	p.font(true, 15)
	titleLines := p.wrap(paper.Title, w)
	titleH := 7.6 * p.k
	for i, line := range titleLines {
		p.text(line, x, p.baseline(y+float64(i)*titleH, titleH), colText, "left")
	}
	y += float64(len(titleLines))*titleH + 1.0*p.k
	p.rule(x, y, x+w, y, colBlack, 0.5)
	y += 3.0 * p.k
	y += infoGrid(p, paper.Facts, x, y, w) + 5*p.k

	// 本体: 3 列。列の高さのいちばん高いところが、本体の下端
	colW := bodyColumnWidth
	colX := func(i int) float64 {
		cx := x
		for j := 0; j < i; j++ {
			cx += colW(j) + gutter
		}
		return cx
	}
	gap := 4.5 * p.k
	left := p.heading("背景・現状", colX(0), y, colW(0))
	left += p.paragraph(paper.Summary, colX(0), y+left, colW(0), true, 10, colText)
	if paper.Chart != nil {
		left += gap + p.chart(*paper.Chart, colX(0), y+left+gap, colW(0))
	}
	if len(paper.Table.Columns) > 0 {
		left += gap + p.table(paper.Table, colX(0), y+left+gap, colW(0))
	}
	middle := p.heading("分析", colX(1), y, colW(1))
	for i, s := range paper.Analysis {
		if i > 0 {
			middle += gap
		}
		middle += p.section(s, colX(1), y+middle, colW(1))
	}
	body := math.Max(left, middle)
	right := measures(p, paper.Measures, colX(2), y, colW(2), body)
	bottom := y + math.Max(body, right)

	// 下の帯: 根拠と、値が架空である注記と、アプリ名
	footY := frameY + frameH - padding - foot
	p.rule(x, footY, x+w, footY, colRule, 0.2)
	drawFooter(p, paper, x, footY+1.6, w)

	if p.err != nil {
		return layout{}, p.err
	}
	return layout{pdf: pdf, scale: scale, bottom: bottom, limit: limit, squeezed: p.squeezed}, nil
}

// infoGrid は、上の帯の条件の表（項目と値を 3 組ずつ。最後の行が足りないときは、最後の値を横いっぱいに広げる）。高さを返す。
func infoGrid(p *pen, facts []chat.PaperFact, x, y, w float64) float64 {
	if len(facts) == 0 {
		return 0
	}
	const pairs = 3
	p.font(true, bodyPt)
	var label float64
	for _, f := range facts {
		label = math.Max(label, p.width(f.Term))
	}
	label += 2*p.padX() + 0.6
	value := (w - pairs*label) / pairs
	widths := make([]float64, 0, 2*pairs)
	for i := 0; i < pairs; i++ {
		widths = append(widths, label, value)
	}
	var rows [][]gcell
	for i := 0; i < len(facts); i += pairs {
		var row []gcell
		last := min(pairs, len(facts)-i)
		for j := 0; j < last; j++ {
			f := facts[i+j]
			cell := gcell{t: f.Text}
			if j == last-1 && last < pairs {
				cell.span = 1 + 2*(pairs-last)
			}
			row = append(row, gcell{t: f.Term, bold: true, fill: &colHead, color: colBody}, cell)
		}
		rows = append(rows, row)
	}
	return p.grid(x, y, widths, rows)
}

// measures は、右の欄（対策・担当・期日・確かめる日）。人が書いた文を載せ、空なら手で書く線を引く。
// 対策の枠は、本体の高さ（body）まで伸ばす。高さを返す。
func measures(p *pen, m chat.Measures, x, y, w, body float64) float64 {
	top := y
	y += p.heading("対策・フォロー", x, y, w)
	small := []struct{ label, text string }{{"担当", m.Owner}, {"期日", m.Due}, {"確かめる日", m.Check}}
	smallH := 13.0 * p.k
	gap := 2.4 * p.k
	actionH := math.Max(70*p.k, top+body-y-float64(len(small))*(smallH+gap))
	y += box(p, "対策", m.Action, x, y, w, actionH) + gap
	for _, s := range small {
		y += box(p, s.label, s.text, x, y, w, smallH) + gap
	}
	return y - gap - top
}

// box は、見出しつきの枠。文がなければ、手で書くための線を引く。文が枠より長ければ、枠を伸ばす。高さを返す。
func box(p *pen, label, text string, x, y, w, h float64) float64 {
	p.font(true, 7.5)
	labelH := 4.6 * p.k
	inner := w - 2*p.padX()
	p.font(false, 9)
	lh := p.lineH() * 1.1
	lines := p.wrap(text, inner)
	if text != "" {
		h = math.Max(h, labelH+float64(len(lines))*lh+2*p.padY())
	}
	p.box(x, y, w, h, &colWhite, &colRule, 0.3)
	p.font(true, 7.5)
	p.text(label, x+p.padX(), p.baseline(y+0.4*p.k, labelH), colBody, "left")
	if text == "" {
		for ly := y + labelH + 6.5*p.k; ly < y+h-1.5*p.k; ly += 6.5 * p.k {
			p.rule(x+p.padX(), ly, x+w-p.padX(), ly, colWrite, 0.15)
		}
		return h
	}
	p.font(false, 9)
	for i, line := range lines {
		p.text(line, x+p.padX(), p.baseline(y+labelH+float64(i)*lh, lh), colText, "left")
	}
	return h
}

// 下の帯は、縮尺によらず同じ大きさの字で描く（根拠の文が長くても読める大きさ）。
const footPt = 7.0

func footerLines(p *pen, paper chat.Paper, w float64) (basis, note []string, lh float64) {
	saved := p.k
	p.k = 1
	defer func() { p.k = saved }()
	p.font(true, 8)
	brandW := p.width(brand)
	p.font(false, footPt)
	lh = p.lineH() * 1.05
	if paper.Basis != "" {
		basis = p.wrap("根拠: "+paper.Basis, w-brandW-6)
	}
	note = p.wrap(paper.Note, w-brandW-6)
	return basis, note, lh
}

func footer(p *pen, paper chat.Paper, w float64) float64 {
	basis, note, lh := footerLines(p, paper, w)
	return float64(len(basis)+len(note))*lh + 3.2
}

func drawFooter(p *pen, paper chat.Paper, x, y, w float64) {
	basis, note, lh := footerLines(p, paper, w)
	saved := p.k
	p.k = 1
	defer func() { p.k = saved }()
	p.font(true, 8)
	p.text(brand, x+w, p.baseline(y, lh), colMuted, "right")
	p.font(false, footPt)
	for _, line := range basis {
		p.text(line, x, p.baseline(y, lh), colBody, "left")
		y += lh
	}
	for _, line := range note {
		p.text(line, x, p.baseline(y, lh), colMuted, "left")
		y += lh
	}
}
