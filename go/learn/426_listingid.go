package learn

// A published listing is immutable. A refresh allocates a new listing,
// even when the printable names and their descriptions stay the same.
type ShopListing struct{ Names []string }
type ListingSource struct{ Active *ShopListing }

func PinListing(source *ListingSource, name string) func() bool {
	if source == nil || source.Active == nil {
		return func() bool { return false }
	}
	captured := source.Active
	for _, offered := range captured.Names {
		if offered == name {
			return func() bool { return source.Active == captured }
		}
	}
	return func() bool { return false }
}
