package chat

import "time"

// A3 のレポート（docs/adr/0059-a3-report.md）の部品。画面の紙と PDF は、同じ部品から描く。
// 数字の欄は、会話に残った答えと、同じ条件の集計から作る。対策の欄（Measures）は、人が書いた文をそのまま載せる。AI は使わない。

// MeasureMaxRunes は、対策の欄の 1 つに書ける文字数の上限。
const MeasureMaxRunes = 200

// PaperTableRows は、紙の表に載せる行の上限。全部は CSV で保存する（C-11）。
const PaperTableRows = 10

// PaperBreakdownRows は、中の欄の内訳に載せる行の上限（寄与の大きい順）。
const PaperBreakdownRows = 5

// Paper は、A3 横 1 枚のレポート。
type Paper struct {
	Title    string         // 上の帯: 題（質問の文）
	Facts    []PaperFact    // 上の帯: 期間・店舗・カテゴリ・データの最終日・作成日・作った人
	Created  time.Time      // 作った時刻（PDF の情報に入れる）
	Summary  string         // 左: 要点の 1 行（ADR-0044 の型）
	Chart    *PaperChart    // 左: 主なグラフ。ないときは nil
	Table    PaperTable     // 左: 結果の表（上位 PaperTableRows 行まで）
	Analysis []PaperSection // 中: 前年の同じ期間との差・内訳、または欠品の見込み・発注点
	Measures Measures       // 右: 人が書く欄
	Basis    string         // 下の帯: 根拠（使った集計と条件）
	Note     string         // 下の帯: 値はすべて架空です
}

// PaperFact は、項目と値。
type PaperFact struct{ Term, Text string }

// PaperColumn は、表の列。Numeric の列は右に寄せる。
type PaperColumn struct {
	Label   string
	Numeric bool
}

// PaperTable は、見出しと行（文字にした値）。Note は、表の下の注（「全 42 行のうち 10 行」など）。
type PaperTable struct {
	Columns []PaperColumn
	Rows    [][]string
	Note    string
}

// PaperSection は、中の欄の 1 つのまとまり。
type PaperSection struct {
	Title string
	Facts []PaperFact
	Table PaperTable
	Note  string
}

// グラフの形
const (
	ChartLine = "line" // 時系列（横が日付・月）
	ChartBar  = "bar"  // 名前ごとの横棒
)

// PaperSeries は、グラフの 1 本の線（棒）。Values は Labels と同じ並びで、値のない所は nil。
type PaperSeries struct {
	Name   string
	Values []*float64
	Dashed bool // 予測・前の年など、実績でない線
}

// PaperChart は、主なグラフ。
type PaperChart struct {
	Type   string
	Title  string
	Unit   string // 縦の軸（横棒では横の軸）の単位（「円」「個」）
	Labels []string
	Series []PaperSeries
}

// Measures は、右の欄に人が書く文。空なら、紙に空の枠を出す（印刷して手で書ける）。
type Measures struct {
	Action string // 対策
	Owner  string // 担当
	Due    string // 期日
	Check  string // 確かめる日
}
