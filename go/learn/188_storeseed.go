package learn

func SeedFromLegacy(hasTable, hasGlobal, compatible bool) bool {
	if hasTable || hasGlobal {
		return false
	}
	return compatible
}
