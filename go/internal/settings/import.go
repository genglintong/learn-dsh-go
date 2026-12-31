package settings

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"go.yaml.in/yaml/v3"
)

type Imported struct{ Applied, Skipped int }

func sectionName(key string) string {
	switch key {
	case "ui-developer-tools":
		return "ui-settings"
	case "ui-onboarding":
		return "ui-settings-general"
	case "shell":
		if runtime.GOOS == "windows" {
			return "pwsh-sandbox"
		}
		return "bash-sandbox"
	}
	return key
}

// ImportLegacy only runs when the owner explicitly supplies the directory.
// Claim by linking first so a previous .imported file cannot be overwritten.
func (f *Forms) ImportLegacy(ctx context.Context, home string) (Imported, error) {
	var summary Imported
	if !filepath.IsAbs(home) || ctx.Err() != nil {
		return summary, ErrRejected
	}
	path := filepath.Join(home, "settings.yaml")
	src, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return summary, nil
	}
	const limit = 4 << 20
	if err != nil || !src.Mode().IsRegular() || src.Size() > limit {
		return summary, ErrRejected
	}
	fd, err := os.Open(path)
	if err != nil {
		return summary, ErrRejected
	}
	defer fd.Close()
	opened, err := fd.Stat()
	if err != nil || !os.SameFile(src, opened) {
		return summary, ErrRejected
	}
	raw, err := io.ReadAll(io.LimitReader(fd, limit+1))
	if err != nil || len(raw) > limit {
		return summary, ErrRejected
	}
	var doc yaml.Node
	if yaml.Unmarshal(raw, &doc) != nil {
		return summary, ErrRejected
	}
	var entries []*yaml.Node
	if len(doc.Content) > 0 && doc.Content[0].Tag != "!!null" {
		if doc.Content[0].Kind != yaml.MappingNode {
			return summary, ErrRejected
		}
		entries = doc.Content[0].Content
	}
	marker := path + ".imported"
	if os.Link(path, marker) != nil {
		return summary, ErrRejected
	}
	old, err := os.Lstat(path)
	if err != nil || !os.SameFile(old, src) || os.Remove(path) != nil {
		return summary, ErrRejected
	}
	for i := 0; i < len(entries); i += 2 {
		if err := ctx.Err(); err != nil {
			return summary, err
		}
		var section Fields
		if entries[i+1].Decode(&section) != nil || f.Update(ctx, sectionName(entries[i].Value), section, nil) != nil {
			summary.Skipped++
		} else {
			summary.Applied++
		}
	}
	return summary, nil
}
