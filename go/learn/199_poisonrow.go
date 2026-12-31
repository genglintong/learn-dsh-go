package learn

type BasketView struct {
	Title  string
	Amount int
}

func RepairPair(cache BasketView, titleOK, priceOK bool, initial string, deltas []int) BasketView {
	if titleOK && priceOK {
		return cache
	}
	fresh := BasketView{Title: initial}
	for _, n := range deltas {
		fresh.Amount += n
	}
	return fresh
}
