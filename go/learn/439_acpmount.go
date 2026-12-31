package learn

import (
	"net/url"
	"path/filepath"
)

type DeskEndpoint struct{ Name, Kind, Target, Dir string }

// Names have already been normalized. This stage does not start processes.
func DeskMounts(dir string, rows []DeskEndpoint) ([]DeskEndpoint, bool) {
	seen := map[string]bool{}
	var out []DeskEndpoint
	for _, item := range rows {
		if item.Name == "" || seen[item.Name] {
			return nil, false
		}
		seen[item.Name] = true
		switch item.Kind {
		case "stdio":
			if !filepath.IsAbs(item.Target) {
				return nil, false
			}
			item.Dir = dir
		case "http":
			u, err := url.Parse(item.Target)
			if err != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" {
				return nil, false
			}
			item.Dir = ""
			item.Kind = "streamable-http"
		default:
			return nil, false
		}
		out = append(out, item)
	}
	return out, true
}
