package learn

func InspectDesk(provider, method string, value any, available map[string]string) string {
	if provider != "Config" {
		return "INSPECT_PROVIDER_NOT_FOUND"
	}
	if method != "listConfigs" {
		return "INSPECT_METHOD_NOT_FOUND"
	}
	key, valid := value.(string)
	if !valid {
		return "INSPECT_INVALID_INPUT"
	}
	if key == "" {
		return "INVALID_ARGS"
	}
	if state, ok := available[key]; ok {
		return state
	}
	return "INSPECT_TARGET_NOT_FOUND"
}
