package learn

import "errors"

func RecoverPreset(header, fallback string, selections []string) (string, error) {
	id := header
	for _, next := range selections {
		if next == "" {
			return "", errors.New("损坏的选择")
		}
		id = next
	}
	if id == "" {
		id = fallback
	}
	return id, nil
}
