package analytics

import (
	"fmt"
	"time"
)

// RelativePeriod は、データの最終日を基準にした期間の言い方（D-13）。
type RelativePeriod string

const (
	ThisMonth  RelativePeriod = "this_month"   // 今月
	LastMonth  RelativePeriod = "last_month"   // 先月
	Last4Weeks RelativePeriod = "last_4_weeks" // 直近 4 週
	// Last3Months は、最終日の月を入れた 3 か月。ガイドで選べる（AI の道具には入れていない）
	Last3Months RelativePeriod = "last_3_months" // 直近 3 か月
)

// ResolvePeriod は、言い方を日付の範囲にする。to の日を含む。基準は今日ではなく、データの最終日 lastDay。
func ResolvePeriod(period RelativePeriod, lastDay time.Time) (from, to time.Time, err error) {
	thisMonth := FirstOfMonth(lastDay)
	switch period {
	case ThisMonth:
		return thisMonth, lastDay, nil
	case LastMonth:
		return thisMonth.AddDate(0, -1, 0), thisMonth.AddDate(0, 0, -1), nil
	case Last4Weeks:
		return lastDay.AddDate(0, 0, -27), lastDay, nil
	case Last3Months:
		return thisMonth.AddDate(0, -2, 0), lastDay, nil
	default:
		return from, to, fmt.Errorf("%w: 一覧にない期間の言い方です", ErrInvalidQuery)
	}
}

// FirstOfMonth は、day の月の 1 日。
func FirstOfMonth(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// MonthPeriod は、month（1 日）の月のうち、データのある期間。to の日を含む。last はデータの最後の日。
// 月の最後の日までデータがあれば、月のまるごと（docs/adr/0088-month-to-date.md）。
func MonthPeriod(month, last time.Time) (from, to time.Time) {
	end := month.AddDate(0, 1, -1)
	if !last.Before(month) && last.Before(end) {
		end = last
	}
	return month, end
}

// PeriodMonthsAgo は、from から to の期間を months か月前にずらす。1 日から月末までなら、移った先もまるごと 1 か月。
// 月の途中の期間は、同じ日付どうしにして、日数をそろえる。
func PeriodMonthsAgo(from, to time.Time, months int) (time.Time, time.Time) {
	wholeMonth := from.Day() == 1 && to.AddDate(0, 0, 1).Day() == 1
	return monthsAgo(from, months, false), monthsAgo(to, months, wholeMonth)
}

// monthsAgo は、day の months か月前の同じ日。toEnd のときと、移った先の月にその日がないときは、月末。
func monthsAgo(day time.Time, months int, toEnd bool) time.Time {
	first := FirstOfMonth(day).AddDate(0, -months, 0)
	end := first.AddDate(0, 1, -1)
	if toEnd || day.Day() > end.Day() {
		return end
	}
	return first.AddDate(0, 0, day.Day()-1)
}
