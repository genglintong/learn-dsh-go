package learn

type PriceLayer struct {
	ID     string
	Insert bool
	Price  int
}

// Exclude local overrides for target, not the row that introduced it.
func InheritedPrice(target string, current int, profile []PriceLayer) int {
	for _, p := range profile {
		if p.ID != target {
			continue
		}
		if p.Insert {
			current = p.Price
		}
	}
	return current
}
