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
	thisMonth := firstOfMonth(lastDay)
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

func firstOfMonth(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
}
