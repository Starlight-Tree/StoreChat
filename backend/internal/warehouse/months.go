package warehouse

// Months は、first から last までの全部の月を、順に返す。first が last より後なら、空。
func Months(first, last Month) []Month {
	var months []Month
	for month := first; !month.start.After(last.start); month = next(month) {
		months = append(months, month)
	}
	return months
}

// next は、次の月。
func next(month Month) Month { return Month{start: month.End()} }
