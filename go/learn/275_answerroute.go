package learn

type ReplyRoute struct{ Provider, Model string }

func SummaryProvider(answered, header, fallback ReplyRoute) ReplyRoute {
	if answered.Provider != "" && answered.Model != "" {
		return answered
	}
	if header.Provider != "" && header.Model != "" {
		return header
	}
	return fallback
}
