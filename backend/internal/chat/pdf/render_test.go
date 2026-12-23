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

// fitted は、Render が選ぶ縮尺で描いたときの、本体の下端と限界。
func fitted(t *testing.T, paper chat.Paper) (bottom, limit float64) {
	t.Helper()
	for scale := 1.3; ; scale -= 0.05 {
		_, b, l, err := draw(paper, scale)
		if err != nil {
			t.Fatal(err)
		}
		if b <= l || scale < 0.72 {
			return b, l
		}
	}
}
