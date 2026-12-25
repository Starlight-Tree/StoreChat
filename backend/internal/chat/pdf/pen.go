package pdf

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/signintech/gopdf"
)

// 描く道具（MixSim の backend/internal/reportpdf と同じ作り）。単位は mm。

type rgb struct{ r, g, b uint8 }

var (
	colText       = rgb{0x1f, 0x23, 0x28}
	colBody       = rgb{0x4a, 0x51, 0x5b}
	colMuted      = rgb{0x5c, 0x64, 0x70}
	colRule       = rgb{0xb4, 0xba, 0xc4}
	colRuleStrong = rgb{0x4a, 0x51, 0x5b}
	colHead       = rgb{0xee, 0xf0, 0xf3}
	colWhite      = rgb{0xff, 0xff, 0xff}
	colBlack      = rgb{0x0f, 0x12, 0x16}
	colGrid       = rgb{0xe1, 0xe4, 0xe9}
	colAxis       = rgb{0x8a, 0x91, 0x9b}
	colWrite      = rgb{0xc9, 0xce, 0xd6} // 手で書く欄の線
	// グラフの色（画面のグラフと同じ順）
	seriesColors = []rgb{{0x25, 0x7d, 0xe0}, {0xf4, 0x72, 0x30}, {0x00, 0xb8, 0x94}, {0x2c, 0x4f, 0xcf}, {0x8a, 0x91, 0x9b}}
)

const (
	familyRegular = "regular"
	familyBold    = "bold"
	bodyPt        = 8.5
	subPt         = 6.8
)

type widthKey struct {
	bold bool
	size float64
	r    rune
}

// pen は、gopdf を包んだ描画の道具。最初の失敗を覚えて、あとの描画を止める。
type pen struct {
	pdf    *gopdf.GoPdf
	err    error
	k      float64 // 縮尺（1 が基準）
	bold   bool
	size   float64 // いまの文字の大きさ（pt）
	widths map[widthKey]float64
	// squeezed は、見出しか値が語の途中で折れる幅まで、列を狭めた表を描いたか（choose が、大きさを下げて避ける）
	squeezed bool
}

func (p *pen) fail(err error) {
	if p.err == nil && err != nil {
		p.err = err
	}
}

// mm は、pt を mm にする。
func mm(pt float64) float64 { return pt * 25.4 / 72 }

func (p *pen) font(bold bool, pt float64) {
	p.bold, p.size = bold, pt*p.k
	family := familyRegular
	if bold {
		family = familyBold
	}
	p.fail(p.pdf.SetFont(family, "", p.size))
}

// width は、いまの文字の大きさでの文字列の幅（mm）。1 文字ずつ測って足す。
func (p *pen) width(s string) float64 {
	var sum float64
	for _, r := range s {
		key := widthKey{p.bold, p.size, r}
		w, ok := p.widths[key]
		if !ok {
			var err error
			w, err = p.pdf.MeasureTextWidth(string(r))
			p.fail(err)
			p.widths[key] = w
		}
		sum += w
	}
	return sum
}

// wrap は、幅 w（mm）に収まるように行に分ける。英数字の連なりは途中で切らず、日本語は 1 文字ごとに切れる。
// 行頭に来てはいけない文字（閉じかっこ・句読点）は前の行に残す。改行（\n）では必ず行を分ける。
func (p *pen) wrap(s string, w float64) []string {
	if s == "" {
		return []string{""}
	}
	var lines []string
	for _, paragraph := range strings.Split(s, "\n") {
		lines = append(lines, p.wrapLine(paragraph, w)...)
	}
	return lines
}

func (p *pen) wrapLine(s string, w float64) []string {
	if s == "" {
		return []string{""}
	}
	var tokens []string
	var word []rune
	flush := func() {
		if len(word) > 0 {
			tokens = append(tokens, string(word))
			word = word[:0]
		}
	}
	for _, r := range s {
		switch {
		case r == ' ':
			flush()
			tokens = append(tokens, " ")
		case r < 0x80 || strings.ContainsRune("−±％", r):
			word = append(word, r)
		default:
			flush()
			tokens = append(tokens, string(r))
		}
	}
	flush()
	var lines []string
	var line string
	var lineW float64
	for _, token := range tokens {
		tokenW := p.width(token)
		if token == " " && line == "" {
			continue
		}
		if lineW+tokenW > w && line != "" && token != " " && !noLineStart(token) {
			// 行の終わりに来てはいけない文字（開きかっこ）は、次の行へ送る
			carry := ""
			if r, size := utf8.DecodeLastRuneInString(line); noLineEnd(r) && utf8.RuneCountInString(line) > 1 {
				line, carry = line[:len(line)-size], string(r)
			}
			lines = append(lines, strings.TrimRight(line, " "))
			line, lineW = carry, p.width(carry)
		}
		line += token
		lineW += tokenW
	}
	if line != "" {
		lines = append(lines, strings.TrimRight(line, " "))
	}
	// 最後の行が日本語 1 文字だけにならないよう、前の行の最後の 1 文字を下ろす
	if n := len(lines); n >= 2 {
		last, prev := []rune(lines[n-1]), []rune(lines[n-2])
		if len(last) == 1 && last[0] >= 0x80 && len(prev) >= 3 && prev[len(prev)-1] >= 0x80 {
			lines[n-2] = string(prev[:len(prev)-1])
			lines[n-1] = string(prev[len(prev)-1]) + lines[n-1]
		}
	}
	return lines
}

func noLineEnd(r rune) bool { return strings.ContainsRune("（「『【〔", r) }

func noLineStart(token string) bool {
	r := []rune(token)
	return len(r) == 1 && strings.ContainsRune("、。，．）」』】〕％%:：;；!！?？ー", r[0])
}

// text は、baseline の位置に文字を置く。align は left・right・center（x は、それぞれ左端・右端・中央）。
func (p *pen) text(s string, x, baseline float64, c rgb, align string) {
	if s == "" || p.err != nil {
		return
	}
	switch align {
	case "right":
		x -= p.width(s)
	case "center":
		x -= p.width(s) / 2
	}
	p.pdf.SetTextColor(c.r, c.g, c.b)
	p.pdf.SetXY(x, baseline)
	p.fail(p.pdf.Text(s))
}

func (p *pen) stroke(c rgb, lw float64) {
	p.pdf.SetStrokeColor(c.r, c.g, c.b)
	p.pdf.SetLineWidth(lw * p.k)
}

// box は、長方形。fill・line のどちらかが nil なら、その分は描かない。
func (p *pen) box(x, y, w, h float64, fill, line *rgb, lw float64) {
	if p.err != nil || (fill == nil && line == nil) {
		return
	}
	style := ""
	if fill != nil {
		p.pdf.SetFillColor(fill.r, fill.g, fill.b)
		style += "F"
	}
	if line != nil {
		p.stroke(*line, lw)
		style += "D"
	}
	p.pdf.RectFromUpperLeftWithStyle(x, y, w, h, style)
}

func (p *pen) rule(x1, y1, x2, y2 float64, c rgb, lw float64) {
	if p.err != nil {
		return
	}
	p.stroke(c, lw)
	p.pdf.Line(x1, y1, x2, y2)
}

// dashed は、破線を引く。
func (p *pen) dashed(x1, y1, x2, y2 float64, c rgb, lw float64) {
	p.pdf.SetCustomLineType([]float64{1.2 * p.k, 0.9 * p.k}, 0)
	p.rule(x1, y1, x2, y2, c, lw)
	p.pdf.SetLineType("solid")
}

func (p *pen) polygon(points []gopdf.Point, fill, line *rgb, lw float64) {
	if p.err != nil || len(points) < 3 || (fill == nil && line == nil) {
		return
	}
	style := ""
	if fill != nil {
		p.pdf.SetFillColor(fill.r, fill.g, fill.b)
		style += "F"
	}
	if line != nil {
		p.stroke(*line, lw)
		style += "D"
	}
	p.pdf.Polygon(points, style)
}

// dot は、円（多角形で近似する）。
func (p *pen) dot(cx, cy, r float64, fill, line *rgb, lw float64) {
	points := make([]gopdf.Point, 0, 24)
	for i := 0; i < 24; i++ {
		a := 2 * math.Pi * float64(i) / 24
		points = append(points, gopdf.Point{X: cx + r*math.Cos(a), Y: cy + r*math.Sin(a)})
	}
	p.polygon(points, fill, line, lw)
}

func (p *pen) padX() float64 { return 1.8 * p.k }
func (p *pen) padY() float64 { return 1.0 * p.k }

// lineH は、いまの文字の大きさでの 1 行の高さ（mm）。
func (p *pen) lineH() float64 { return mm(p.size) * 1.42 }

// baseline は、高さ h の行（上端 top）の中央に文字を置くときの基準線。
func (p *pen) baseline(top, h float64) float64 { return top + h/2 + mm(p.size)*0.33 }

// heading は、欄の見出し（太字と下線）。高さを返す。
func (p *pen) heading(s string, x, y, w float64) float64 {
	p.font(true, 10.5)
	h := 5.6 * p.k
	p.text(s, x, p.baseline(y, h), colText, "left")
	p.rule(x, y+h+0.6*p.k, x+w, y+h+0.6*p.k, colRuleStrong, 0.35)
	return h + 3.2*p.k
}

// subheading は、欄の中のまとまりの見出し。高さを返す。
func (p *pen) subheading(s string, x, y float64) float64 {
	p.font(true, 9)
	h := 4.8 * p.k
	p.text(s, x, p.baseline(y, h), colText, "left")
	return h
}

// paragraph は、折り返した文。高さを返す。
func (p *pen) paragraph(s string, x, y, w float64, bold bool, pt float64, c rgb) float64 {
	if s == "" {
		return 0
	}
	p.font(bold, pt)
	lh := p.lineH() * 1.05
	lines := p.wrap(s, w)
	for i, line := range lines {
		p.text(line, x, p.baseline(y+float64(i)*lh, lh), c, "left")
	}
	return float64(len(lines)) * lh
}

// note は、小さな注（折り返す）。高さを返す。
func (p *pen) note(s string, x, y, w float64) float64 {
	return p.paragraph(s, x, y, w, false, subPt, colMuted)
}

// number は、グラフの数（目盛りと棒の値）。3 桁ごとのカンマで、小数は 2 桁までに丸める（画面の紙 frontend/components/a3-paper.tsx と同じ）。
func number(v float64) string {
	v = math.Round(v*100) / 100
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return commas(strconv.FormatInt(int64(v), 10))
	}
	whole, frac, _ := strings.Cut(strconv.FormatFloat(v, 'f', -1, 64), ".")
	return commas(whole) + "." + frac
}

func commas(digits string) string {
	sign := ""
	if strings.HasPrefix(digits, "-") {
		sign, digits = "−", digits[1:]
	}
	var b strings.Builder
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return sign + b.String()
}
