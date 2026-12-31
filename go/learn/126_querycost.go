package learn

// Lists contains one element per IN clause, counting bound values only.
type WhereCost struct {
	Within                bool
	Ends, OneAvailability int
	Lists                 []int
}

func FitsWhere(w WhereCost) bool {
	clauses := w.Ends + w.OneAvailability + len(w.Lists)
	params := 12 + w.Ends
	if w.Within {
		clauses++
		params++
	}
	for _, n := range w.Lists {
		params += n
	}
	return clauses <= 14 && params <= 32766
}
