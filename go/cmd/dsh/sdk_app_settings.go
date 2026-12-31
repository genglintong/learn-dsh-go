package main

import "dsh-lesson/internal/appspec"

type sdkDesktopSettings struct {
	disabled     appspec.Disabled
	clock, cards bool
	zone         string
	refresh      int64
	maxFiles     int
}

func desktopDefaults(application string) sdkDesktopSettings {
	enabled := application == "sdk"
	return sdkDesktopSettings{disabled: appspec.Disabled{}, clock: enabled, zone: sdkProcessTimeZone(), refresh: 600000, cards: enabled, maxFiles: 8}
}

func (s *sdkDesktopSettings) patch(id string, entry map[string]any) bool {
	if len(entry) < 2 || !appspec.ApplicationRow(id) {
		return false
	}
	for key, value := range entry {
		switch key {
		case "id":
		case "disabled":
			off, ok := value.(bool)
			if !ok {
				return false
			}
			s.disabled[id] = off
			if id == clockKind {
				s.clock = !off
			}
		case "config":
			fields, ok := value.(map[string]any)
			if !ok {
				return false
			}
			// Cordis replaces the entire config for a row, retaining its activation.
			switch id {
			case clockKind:
				s.zone, s.refresh = sdkProcessTimeZone(), 600000
			case "action-cards":
				s.cards = true
			case "present":
				s.maxFiles = 8
			case "tool-ask-user":
				continue // parsed by sdkQuestionConfig
			}
			for k, v := range fields {
				switch {
				case id == "present" && k == "maxFiles":
					n, ok := catalogInteger(v)
					if !ok || n > 1<<53-1 {
						return false
					}
					s.maxFiles = int(n)
				case id == "action-cards" && k == "enabled":
					enabled, ok := v.(bool)
					if !ok {
						return false
					}
					s.cards = enabled
				case id == clockKind && k == "timeZone":
					zone, ok := v.(string)
					if !ok {
						return false
					}
					s.zone = sdkCanonicalTimeZone(zone)
					if s.zone == "" {
						return false
					}
				case id == clockKind && k == "refreshIntervalMs":
					n, ok := catalogIntegerWithZero(v, true)
					if !ok || n > 1<<53-1 {
						return false
					}
					s.refresh = n
				default:
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}
