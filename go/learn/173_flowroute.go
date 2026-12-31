package learn

func MemberModel(parent string, requested *string) string {
	if requested == nil {
		return parent
	}
	local := *requested
	return local
}
