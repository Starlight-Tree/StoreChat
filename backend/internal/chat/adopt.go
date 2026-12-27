package chat

import (
	"context"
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
)

var (
	// 文字・名前（バッククォート）・コメント。文字の中の記号を、コメントと読まないように、先に当てる
	sqlTokens = regexp.MustCompile("(?s)'(?:[^'\\\\]|\\\\.)*'|\"(?:[^\"\\\\]|\\\\.)*\"|`[^`]*`|--[^\\n]*|#[^\\n]*|/\\*.*?\\*/")
	sqlNames  = regexp.MustCompile("`[^`]*`")
	// 日付を文字として読む所。日付の型の欄には替えられない
	textDate = regexp.MustCompile(`(?i)(?:\b(?:TIMESTAMP|DATETIME|TIME)\s*\(?\s*|\b(?:SAFE\.)?PARSE_\w+\s*\([^()]*,\s*)$`)
	dateCall = regexp.MustCompile(`(?i)\bDATE\s*(\(\s*)?$`)
	anyYear  = regexp.MustCompile(`\b(?:19|20)\d\d(?:\b|-)`)
	// 期間を表示するだけの列（@period_start AS period_start）。ここにしか無ければ、データを期間で絞っていない
	shownPeriod = regexp.MustCompile("(?i)@(?:period_start|period_end)\\s+(?:AS\\s+)?`?(?:period_start|period_end)\\b`?")
	// 月ごとの表と、その月の列
	monthlyTable = regexp.MustCompile(`(?i)\b(?:agg_\w*month|year_month)\b`)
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
	// 期間の初めと終わりの、両方で絞っていること。そうでないと、別の期間を聞かれたときに、違う期間の数を出してしまう
	filters := shownPeriod.ReplaceAllString(sql, "")
	switch {
	case !strings.Contains(filters, "@"+ParameterStart) || !strings.Contains(filters, "@"+ParameterEnd):
		return "", notFiltered
	case anyYear.MatchString(sqlNames.ReplaceAllString(sql, "")):
		return "", otherDates
	}
	return sql, nil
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

// fitsPeriod は、見本の SQL が、答えの期間にそのまま使えるか。月ごとの表には、月の途中までの数が無いので、
// 月の初めから、月の終わり（か、データの最終日）までの期間だけに使える。AI がその場で書いた SQL は見ない。
func (e Explored) fitsPeriod(answer Exploration, data DataPeriod) bool {
	if e.ExampleID == 0 || !monthlyTable.MatchString(e.SQL) {
		return true
	}
	monthEnd := answer.To.AddDate(0, 0, 1).Day() == 1
	return answer.From.Day() == 1 && (monthEnd || answer.To.Equal(data.Last))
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
