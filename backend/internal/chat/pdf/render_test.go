package pdf

import (
	"bytes"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"storechat/internal/chat"
)

func value(v float64) *float64 { return &v }

// samplePaper は、売上の答え（月別・店舗の売上）から作った紙の見本。
func samplePaper(rows int, measures chat.Measures) chat.Paper {
	labels := []string{"2025-12", "2026-01", "2026-02", "2026-03", "2026-04", "2026-05", "2026-06", "2026-07", "2026-08", "2026-09", "2026-10", "2026-11"}
	now, last := make([]*float64, len(labels)), make([]*float64, len(labels))
	for i := range labels {
		now[i] = value(41_000_000 + float64(i%5)*1_800_000)
		last[i] = value(39_500_000 + float64(i%4)*1_500_000)
	}
	table := chat.PaperTable{Columns: []chat.PaperColumn{{Label: "店舗"}, {Label: "売上（円）", Numeric: true}, {Label: "前年同期比", Numeric: true}}}
	for i := 0; i < rows; i++ {
		table.Rows = append(table.Rows, []string{fmt.Sprintf("新宿店 %d", i+1), "12,345,678", "+3.2%"})
	}
	table.Note = fmt.Sprintf("全 %d 行のうち %d 行。全部は、答えの表から CSV で保存できます。", rows, min(rows, chat.PaperTableRows))
	breakdown := chat.PaperTable{
		Columns: []chat.PaperColumn{{Label: "店舗"}, {Label: "今期（円）", Numeric: true}, {Label: "前年（円）", Numeric: true}, {Label: "差（円）", Numeric: true}},
		Rows: [][]string{
			{"渋谷店", "52,100,300", "48,700,100", "+3,400,200"},
			{"新宿店", "61,200,000", "59,100,000", "+2,100,000"},
			{"横浜店", "40,000,000", "41,200,000", "−1,200,000"},
		},
	}
	return chat.Paper{
		Title:   "2026 年 11 月までの 12 か月の、店舗別の売上は？",
		Created: time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC),
		Facts: []chat.PaperFact{
			{Term: "期間", Text: "2025-12-01〜2026-11-30"}, {Term: "店舗", Text: "全店舗"}, {Term: "カテゴリ", Text: "すべて"},
			{Term: "データの最終日", Text: "2026-11-30"}, {Term: "作成日", Text: "2026-12-23"}, {Term: "作った人", Text: "Admin"},
		},
		Summary:  "直近 12 か月の売上は 5 億 1,200 万円で、前の年より 3.2% 多い。",
		Chart:    &chat.PaperChart{Type: chat.ChartLine, Title: "月別の売上", Unit: "円", Labels: labels, Series: []chat.PaperSeries{{Name: "今期", Values: now}, {Name: "前の年", Values: last, Dashed: true}}},
		Table:    table,
		Analysis: []chat.PaperSection{{Title: "前年の同じ期間との差", Facts: []chat.PaperFact{{Term: "今期", Text: "512,000,000 円"}, {Term: "前年", Text: "496,000,000 円"}, {Term: "差", Text: "+16,000,000 円（+3.2%）"}}}, {Title: "店舗別の内訳（差の大きい順に 5 つ）", Table: breakdown}},
		Measures: measures,
		Basis:    "売上の集計（月別・店舗別）。期間 2025-12-01〜2026-11-30。全店舗・すべてのカテゴリ。データの最終日 2026-11-30。",
		Note:     "データはすべて架空のサンプルです。",
	}
}

func pages(out []byte) int { return len(regexp.MustCompile(`/Type /Page\b`).FindAll(out, -1)) }

func TestRenderIsOneA3LandscapePage(t *testing.T) {
	// T-424
	out, err := Render(samplePaper(10, chat.Measures{}))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(out, []byte("%PDF-")) {
		t.Fatalf("PDF の先頭が違う: %q", out[:8])
	}
	if n := pages(out); n != 1 {
		t.Errorf("ページ数 = %d（1 枚に収まるはず）", n)
	}
	// A3 横（420 × 297 mm＝1190.55 × 841.89 pt）
	box := regexp.MustCompile(`/MediaBox \[ 0 0 ([\d.]+) ([\d.]+) \]`).FindSubmatch(out)
	if box == nil || string(box[1]) != "1190.55" || string(box[2]) != "841.89" {
		t.Errorf("ページの大きさ = %q（A3 横 1190.55 × 841.89 のはず）", box)
	}
	if len(out) > 600_000 {
		t.Errorf("大きすぎる: %d バイト（使った文字だけを埋め込むはず）", len(out))
	}
	if path := os.Getenv("A3_PDF_OUT"); path != "" {
		if err := os.WriteFile(path, out, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRenderFitsLongMeasuresOnOnePage(t *testing.T) {
	// T-425: 対策の欄が上限いっぱい（各 200 字）でも、1 枚に収まる
	long := strings.Repeat("対", chat.MeasureMaxRunes)
	out, err := Render(samplePaper(10, chat.Measures{Action: long, Owner: long, Due: long, Check: long}))
	if err != nil {
		t.Fatal(err)
	}
	if n := pages(out); n != 1 {
		t.Errorf("ページ数 = %d（1 枚に収まるはず）", n)
	}
	if bottom, limit := fitted(t, samplePaper(10, chat.Measures{Action: long, Owner: long, Due: long, Check: long})); bottom > limit {
		t.Errorf("本体の下端 %.1f mm が、下の帯（%.1f mm）に重なる", bottom, limit)
	}
}

func TestRenderKeepsTableHeadersOnOneLine(t *testing.T) {
	// 数字の列が広い内訳の表でも、文字の列は見出し（「カテゴリ」）が 1 行に収まる幅を保つ
	paper := samplePaper(10, chat.Measures{})
	paper.Analysis = append(paper.Analysis, chat.PaperSection{Title: "カテゴリ別の内訳（前年との差の大きい順に 5 つ）", Table: chat.PaperTable{
		Columns: []chat.PaperColumn{{Label: "カテゴリ"}, {Label: "今期（円）", Numeric: true}, {Label: "前年（円）", Numeric: true}, {Label: "差（円）", Numeric: true}},
		Rows: [][]string{
			{"菓子", "45,825,483", "42,145,458", "+3,680,025"},
			{"日用品", "107,259,798", "105,258,109", "+2,001,689"},
			{"青果", "49,207,213", "51,103,352", "-1,896,139"},
		},
	}})
	got, err := choose(paper)
	if err != nil {
		t.Fatal(err)
	}
	if got.squeezed {
		t.Errorf("縮尺 %.2f で、文字の列が見出しより狭い（見出しが折り返す）", got.scale)
	}
	if got.bottom > got.limit {
		t.Errorf("本体の下端 %.1f mm が、下の帯（%.1f mm）に重なる", got.bottom, got.limit)
	}
}

// stockPaper は、在庫の答えの紙の見本。中の欄に、欠品の見込み（5 列）と発注点（6 列）の表が入る。
func stockPaper() chat.Paper {
	paper := samplePaper(10, chat.Measures{})
	paper.Analysis = []chat.PaperSection{
		{Title: "欠品の見込み（不足の多い順に 5 つ）", Facts: []chat.PaperFact{{Term: "在庫の日", Text: "2026-11-30"}, {Term: "全部の件数", Text: "212 件"}}, Table: chat.PaperTable{
			Columns: []chat.PaperColumn{{Label: "店舗"}, {Label: "商品"}, {Label: "今の在庫", Numeric: true}, {Label: "次の入庫"}, {Label: "足りない数", Numeric: true}},
			Rows: [][]string{
				{"渋谷店", "唐揚げ（大盛り）", "2", "2026-12-03", "38"},
				{"新宿店", "アーモンドチョコ（期間限定）", "4", "2026-12-02", "35"},
				{"梅田店", "洗濯洗剤", "0", "2026-12-04", "31"},
				{"堺店", "洗濯洗剤（お徳用）", "0", "2026-12-04", "30"},
				{"梅田店", "しょうゆせんべい", "1", "2026-12-02", "29"},
			},
		}},
		{Title: "発注点（欠品で失う売上の多い順に 5 つ）", Facts: []chat.PaperFact{{Term: "全部の件数", Text: "503 件"}}, Table: chat.PaperTable{
			Columns: []chat.PaperColumn{{Label: "店舗"}, {Label: "商品"}, {Label: "今の在庫", Numeric: true}, {Label: "発注点", Numeric: true},
				{Label: "不足の目安", Numeric: true}, {Label: "失う売上の見込み（円）", Numeric: true}},
			Rows: [][]string{
				{"梅田店", "洗濯洗剤", "0", "86.2", "87", "25,600"},
				{"渋谷店", "唐揚げ（大盛り）", "2", "41.8", "40", "10,368"},
				{"堺店", "洗濯洗剤（お徳用）", "0", "27.2", "28", "10,240"},
				{"新宿店", "アーモンドチョコ（期間限定）", "4", "46.2", "43", "8,671"},
				{"梅田店", "しょうゆせんべい", "1", "43.0", "42", "5,800"},
			},
		}},
	}
	return paper
}

func TestRenderBreaksTableHeadersOnlyBeforeUnit(t *testing.T) {
	// T-450: 6 列の発注点の表でも、見出しは語の途中で折れない（折るときは、「の」の後か、単位「（円）」の前で 2 段）。
	// 店舗・日付・数の値は折り返さない。折り返すのは、商品の名前だけで、全角 8 文字の幅は残し、「（」を行の終わりに置かない
	paper := stockPaper()
	got, err := choose(paper)
	if err != nil {
		t.Fatal(err)
	}
	if got.bottom > got.limit {
		t.Errorf("本体の下端 %.1f mm が、下の帯（%.1f mm）に重なる", got.bottom, got.limit)
	}
	p, err := newPen(got.scale)
	if err != nil {
		t.Fatal(err)
	}
	tables := []struct {
		table chat.PaperTable
		width float64
	}{{paper.Table, bodyColumnWidth(0)}}
	for _, s := range paper.Analysis {
		tables = append(tables, struct {
			table chat.PaperTable
			width float64
		}{s.Table, bodyColumnWidth(1)})
	}
	for _, tt := range tables {
		widths, heads := p.columnWidths(tt.table, tt.width)
		for i, c := range tt.table.Columns {
			p.font(true, bodyPt)
			lines := p.wrap(heads[i], widths[i]-2*p.padX())
			ok := len(lines) == 1 && lines[0] == c.Label
			if len(lines) == 2 && lines[0]+lines[1] == c.Label {
				ok = strings.HasSuffix(lines[0], "の") || strings.HasPrefix(lines[1], "（") && strings.HasSuffix(lines[1], "）") && !strings.Contains(lines[1][len("（"):], "（")
			}
			if !ok {
				t.Errorf("縮尺 %.2f で、見出し %q が %q に折れた", got.scale, c.Label, lines)
			}
			if c.Label == "商品" {
				p.font(false, bodyPt)
				if inner, least := widths[i]-2*p.padX(), p.width(strings.Repeat("あ", 8)); inner < least {
					t.Errorf("縮尺 %.2f で、商品の列が %.1f mm（全角 8 文字の %.1f mm より狭い）", got.scale, inner, least)
				}
				for _, row := range tt.table.Rows {
					for _, line := range p.wrap(row[i], widths[i]-2*p.padX()) {
						if strings.HasSuffix(line, "（") {
							t.Errorf("縮尺 %.2f で、商品 %q の行が「（」で終わる: %q", got.scale, row[i], line)
						}
					}
				}
				continue
			}
			p.font(false, bodyPt)
			for _, row := range tt.table.Rows {
				if lines := p.wrap(row[i], widths[i]-2*p.padX()); len(lines) != 1 {
					t.Errorf("縮尺 %.2f で、%s の値 %q が %q に折れた", got.scale, c.Label, row[i], lines)
				}
			}
		}
	}
}

// fitted は、Render が選ぶ縮尺で描いたときの、本体の下端と限界。
func fitted(t *testing.T, paper chat.Paper) (bottom, limit float64) {
	t.Helper()
	got, err := choose(paper)
	if err != nil {
		t.Fatal(err)
	}
	return got.bottom, got.limit
}

// T-530: 値がすべて 0（か、値がない）でも、目盛りの範囲に幅がある。0 の幅で割ると、座標が数でなくなる
func TestChartOfZerosHasARange(t *testing.T) {
	for _, kind := range []string{chat.ChartBar, chat.ChartLine} {
		for name, values := range map[string][]*float64{"すべて 0": {value(0), value(0)}, "値がない": {nil, nil}} {
			chart := chat.PaperChart{Type: kind, Title: "欠品の日数", Unit: "日", Labels: []string{"牛乳", "緑茶"}, Series: []chat.PaperSeries{{Name: "日数", Values: values}}}
			if low, high, step := valueRange(chart); low != 0 || high <= low || step <= 0 {
				t.Errorf("%s・%s: 範囲 %v〜%v（間隔 %v）", kind, name, low, high, step)
			}
			paper := samplePaper(2, chat.Measures{})
			paper.Chart = &chart
			if _, err := Render(paper); err != nil {
				t.Errorf("%s・%s: %v", kind, name, err)
			}
		}
	}
}

// T-544: グラフの数（目盛りと棒の値）は、画面の紙と同じ、小数 2 桁までで書く
func TestChartNumbersKeepTwoDecimals(t *testing.T) {
	for v, want := range map[float64]string{16.729867: "16.73", -3.456: "−3.46", 12.3: "12.3", 0.996: "1", 1234.567: "1,234.57", 41_000_000: "41,000,000", 0: "0"} {
		if got := number(v); got != want {
			t.Errorf("%v → %q（期待は %q）", v, got, want)
		}
	}
}
