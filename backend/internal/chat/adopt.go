package chat

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"storechat/internal/usage"
)

// 人が確かめた SQL を、次の質問の見本にする（docs/adr/0075-adopted-queries.md）。

const verifiedMessage = "人が確かめた SQL で調べました。"

// 見本の SQL の、期間を入れ替えられる欄の名前。結果の期間の列（periodStart・periodEnd）と同じ
const (
	ParameterStart = periodStart
	ParameterEnd   = periodEnd
)

// Adoptions は、採用した SQL。
type Adoptions interface {
	Adopted(ctx context.Context) ([]usage.AdoptedQuery, error)
}

// NotAdoptable は、その SQL を採用できない理由。画面に出す文。
type NotAdoptable string

func (n NotAdoptable) Error() string { return string(n) }

const (
	periodByRow NotAdoptable = "行ごとに期間が違うので、採用できません。"
	notFiltered NotAdoptable = "SQL が、期間の初めと終わりの日で絞っていないので、採用できません。"
	oneDay      NotAdoptable = "期間が 1 日だけなので、採用できません。"
	otherDates  NotAdoptable = "期間のほかの日付や、期間に合わせて替えられない日付があるので、採用できません。"
	otherUses   NotAdoptable = "期間の日付を、決まった絞り方と表示のほかで使っているので、採用できません。"
	fixedValues NotAdoptable = "期間に合わせて変わらない、日付の計算や決まった数での割り算があるので、採用できません。"
)

var (
	// 文字・名前（バッククォート）・コメント。文字の中の記号を、コメントと読まないように、先に当てる
	sqlTokens = regexp.MustCompile("(?s)'(?:[^'\\\\]|\\\\.)*'|\"(?:[^\"\\\\]|\\\\.)*\"|`[^`]*`|--[^\\n]*|#[^\\n]*|/\\*.*?\\*/")
	// 日付を文字として読む所。日付の型の欄には替えられない
	textDate = regexp.MustCompile(`(?i)(?:\b(?:TIMESTAMP|DATETIME|TIME)\s*\(?\s*|\b(?:SAFE\.)?PARSE_\w+\s*\([^()]*,\s*)$`)
	dateCall = regexp.MustCompile(`(?i)\bDATE\s*(\(\s*)?$`)

	// 期間の日付を置けるのは、次の決まった書き方だけ。断る書き方を並べても、別の書き方がすり抜けるため。
	// 絞り込み: 列 BETWEEN 初め AND 終わり、列 >= 初め AND 列 <= 終わり
	betweenPeriod = regexp.MustCompile(`(?i)([A-Za-z_][\w.]*)\s+BETWEEN\s+@period_start\s+AND\s+@period_end\b`)
	rangePeriod   = regexp.MustCompile(`(?i)([A-Za-z_][\w.]*)\s*>=\s*@period_start\s+AND\s+([A-Za-z_][\w.]*)\s*<=\s*@period_end\b`)
	// 月ごとの表の、初めの月だけの絞り込み。この形の見本は、ひと月の期間にだけ使う（fitsPeriod）
	monthPeriod = regexp.MustCompile(`(?i)\b(?:\w+\.)?year_month\s*=\s*@period_start\b`)
	// 期間を表示するだけの列。ここにしか無ければ、データを期間で絞っていない
	shownPeriod = regexp.MustCompile(`(?i)(?:CAST\s*\(\s*@period_start\s+AS\s+DATE\s*\)|@period_start)\s+(?:AS\s+)?period_start\b|(?:CAST\s*\(\s*@period_end\s+AS\s+DATE\s*\)|@period_end)\s+(?:AS\s+)?period_end\b`)

	// 表の名前の前に来る語。表の名前は、プロジェクトの名前に年が入るので、年を探さない
	tableBefore = regexp.MustCompile(`(?i)\b(?:FROM|JOIN)\s*$`)
	plainName   = regexp.MustCompile(`^[A-Za-z_]\w*$`)
	// 見出しや文字の中の年・月（「2026年11月の売上」「11月」「202611」）
	labelDate = regexp.MustCompile(`(?:19|20)\d\d|[0-9０-９]\s*[年月]`)
	// SQL の中の、年・年月・年月日の数（2026・202611・20261115）
	codeDate = regexp.MustCompile(`(?:^|[^0-9.])(?:19|20)\d\d(?:(?:0[1-9]|1[0-2])(?:[0-3]\d)?)?(?:[^0-9]|$)`)
	// 期間に合わせて変わらない値を作る、日付の計算
	dateMath    = regexp.MustCompile(`(?i)\b(?:(?:DATE|DATETIME|TIMESTAMP|TIME)_\w+\s*\(|(?:FORMAT|PARSE)_(?:DATE|DATETIME|TIMESTAMP|TIME)\b|CURRENT_(?:DATE|DATETIME|TIMESTAMP|TIME)\b|LAST_DAY\b|GENERATE_(?:DATE|TIMESTAMP)_ARRAY\b|UNIX_(?:DATE|SECONDS|MILLIS|MICROS)\b|INTERVAL\b)`)
	extractPart = regexp.MustCompile(`(?i)\bEXTRACT\s*\(\s*(\w+)`)
	// 決まった数での割り算（/ 30、SAFE_DIVIDE(x, 30)）。単位を直す 10・100・1000 … は通す
	divisor    = regexp.MustCompile(`/\s*(\d+(?:\.\d+)?)`)
	divideCall = regexp.MustCompile(`(?i)\b(?:SAFE_DIVIDE|IEEE_DIVIDE|DIV)\s*\(`)
	number     = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
	powerOfTen = regexp.MustCompile(`^10*(?:\.0+)?$`)

	// 月ごとの表と、その月の列
	monthlyTable = regexp.MustCompile(`(?i)\b(?:agg_\w*month|year_month)\b`)
	// 流れた SQL の、月を = で絞る所（year_month = DATE '2026-11-01'）。列どうしをつなぐ所（a.year_month = b.year_month）は違う
	monthEquals = regexp.MustCompile(`(?i)\byear_month\s*=\s*(?:@|['"]|DATE\b|CAST\b)`)
)

// Template は、答えの SQL の期間の日付を、入れ替えられる欄に替える。替えられなければ NotAdoptable。
func Template(answer Exploration) (string, error) {
	if slices.ContainsFunc(answer.Columns, func(c ExploredColumn) bool { return c.Name == rowPeriodStart }) {
		return "", periodByRow
	}
	if answer.From.Equal(answer.To) { // どちらの欄に替えるかを、決められない
		return "", oneDay
	}
	sql := sqlTokens.ReplaceAllStringFunc(answer.SQL, func(token string) string {
		if strings.HasPrefix(token, "--") || strings.HasPrefix(token, "#") || strings.HasPrefix(token, "/*") {
			return ""
		}
		return token
	})
	sql = parameterize(sql, answer.From.Format(time.DateOnly), ParameterStart)
	sql = parameterize(sql, answer.To.Format(time.DateOnly), ParameterEnd)

	// 決まった書き方を外していき、残った物を調べる
	code, dated := skeleton(sql)
	filters := 0
	code = betweenPeriod.ReplaceAllStringFunc(code, func(found string) string {
		if column := betweenPeriod.FindStringSubmatch(found)[1]; strings.EqualFold(column, "NOT") || strings.EqualFold(column, "END") {
			return found
		}
		filters++
		return " "
	})
	code = rangePeriod.ReplaceAllStringFunc(code, func(found string) string {
		if columns := rangePeriod.FindStringSubmatch(found); !strings.EqualFold(columns[1], columns[2]) {
			return found
		}
		filters++
		return " "
	})
	code = shownPeriod.ReplaceAllString(monthPeriod.ReplaceAllString(code, " "), " ")
	switch {
	// 期間の初めと終わりの、両方で絞っていること。そうでないと、別の期間を聞かれたときに、違う期間の数を出してしまう
	case filters == 0:
		return "", notFiltered
	case dated || codeDate.MatchString(code):
		return "", otherDates
	case strings.Contains(code, "@"):
		return "", otherUses
	case fixedValue(code):
		return "", fixedValues
	}
	return sql, nil
}

// skeleton は、sql から文字と名前の中身を外した形と、見出しや文字に年月が残っているかを返す。
func skeleton(sql string) (code string, dated bool) {
	var out strings.Builder
	last := 0
	for _, at := range sqlTokens.FindAllStringIndex(sql, -1) {
		out.WriteString(sql[last:at[0]])
		token := sql[at[0]:at[1]]
		last = at[1]
		switch {
		case token[0] == '\'' || token[0] == '"':
			dated = dated || labelDate.MatchString(token)
			out.WriteString("''")
		case token[0] != '`': // コメントは、もう外してある
		case tableBefore.MatchString(out.String()):
			out.WriteString("t")
		default:
			name := token[1 : len(token)-1]
			dated = dated || labelDate.MatchString(name)
			if !plainName.MatchString(name) {
				name = "n"
			}
			out.WriteString(name)
		}
	}
	out.WriteString(sql[last:])
	return out.String(), dated
}

// fixedValue は、code に、期間が変わっても変わらない値（月の番号・日数など）を作る書き方があるか。
func fixedValue(code string) bool {
	if dateMath.MatchString(code) {
		return true
	}
	for _, part := range extractPart.FindAllStringSubmatch(code, -1) {
		if unit := strings.ToUpper(part[1]); unit != "DAYOFWEEK" && unit != "HOUR" { // 曜日と時間帯は、期間で変わらない
			return true
		}
	}
	for _, by := range divisor.FindAllStringSubmatch(code, -1) {
		if !powerOfTen.MatchString(by[1]) {
			return true
		}
	}
	for _, call := range divideCall.FindAllStringIndex(code, -1) {
		if by := arguments(code[call[1]:]); len(by) == 2 && number.MatchString(by[1]) && !powerOfTen.MatchString(by[1]) {
			return true
		}
	}
	return false
}

// arguments は、開きかっこの後ろ（rest）から、その閉じかっこまでを、いちばん外のコンマで分ける。
func arguments(rest string) []string {
	var found []string
	depth, start := 0, 0
	for i, r := range rest {
		switch {
		case r == '(':
			depth++
		case r == ')' && depth == 0:
			return append(found, strings.TrimSpace(rest[start:i]))
		case r == ')':
			depth--
		case r == ',' && depth == 0:
			found = append(found, strings.TrimSpace(rest[start:i]))
			start = i + 1
		}
	}
	return nil
}

// parameterize は、sql の中の date を、@name に替える。前に付く DATE や DATE( ) も、一緒に替える。
func parameterize(sql, date, name string) string {
	var out strings.Builder
	for rest := sql; ; {
		at := strings.Index(rest, date)
		if at < 0 {
			out.WriteString(rest)
			return out.String()
		}
		before, after := rest[:at], rest[at+len(date):]
		// 引用符で囲んだ、日付だけの文字を替える
		quoted := before != "" && after != "" && before[len(before)-1] == after[0] && (after[0] == '\'' || after[0] == '"')
		if !quoted || textDate.MatchString(before[:len(before)-1]) {
			out.WriteString(before + date)
			rest = after
			continue
		}
		before, after = before[:len(before)-1], after[1:]
		if call := dateCall.FindStringSubmatchIndex(before); call != nil {
			if call[2] < 0 { // DATE '…'
				before = before[:call[0]]
			} else if closing := strings.TrimLeft(after, " \t\r\n"); strings.HasPrefix(closing, ")") { // DATE('…')
				before, after = before[:call[0]], closing[1:]
			}
		}
		out.WriteString(before + "@" + name)
		rest = after
	}
}

// fitsPeriod は、見本の SQL が、答えの期間にそのまま使えるかを確かめる。使えなければ、その理由。AI がその場で書いた SQL は見ない。
//   - 月ごとの表には、月の途中までの数が無い。月の初めから、月の終わり（か、データの最終日）までの期間だけに使える。
//   - 月を = で絞る SQL は、初めの月しか読まない。ひと月の期間だけに使える。
func (e Explored) fitsPeriod(answer Exploration, data DataPeriod) error {
	if e.ExampleID == 0 || !monthlyTable.MatchString(e.SQL) {
		return nil
	}
	monthEnd := answer.To.AddDate(0, 0, 1).Day() == 1
	if answer.From.Day() != 1 || !monthEnd && !answer.To.Equal(data.Last) {
		return fmt.Errorf("月ごとの表を使う見本は、月の途中の期間に使えません: %s", span(answer.From, answer.To))
	}
	oneMonth := answer.From.Year() == answer.To.Year() && answer.From.Month() == answer.To.Month()
	if monthEquals.MatchString(e.SQL) && !oneMonth {
		return fmt.Errorf("月を = で絞る見本は、ひと月の期間にだけ使えます: %s", span(answer.From, answer.To))
	}
	return nil
}

// verified は、2 回とも同じ見本が使われたとき、その見本の質問を返す。そうでなければ空。
func verified(found [2]Explored, examples []usage.AdoptedQuery) string {
	if found[0].ExampleID == 0 || found[0].ExampleID != found[1].ExampleID {
		return ""
	}
	for _, example := range examples {
		if example.ID == found[0].ExampleID {
			return example.Question
		}
	}
	return ""
}
