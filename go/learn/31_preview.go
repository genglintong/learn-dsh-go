package learn

import (
	"maps"
	"strings"
)

// FileOp is already parsed. In this exercise an update replaces one line.
type FileOp struct {
	Kind, Path string
	Old, New   string
	End        bool
}

type PreparedFile struct {
	Kind, Path    string
	Before, After string
}

type Rejection struct {
	Number       int
	Path, Reason string
}

// Preview is pure. A later update sees an earlier accepted change, even
// though the caller's input and the real directory have not changed.
func Preview(files map[string]string, ops []FileOp) ([]PreparedFile, []Rejection) {
	draft := map[string]string{}
	maps.Copy(draft, files)
	var ready []PreparedFile
	var problems []Rejection
	for i, op := range ops {
		before, exists := draft[op.Path]
		reject := func(reason string) { problems = append(problems, Rejection{i + 1, op.Path, reason}) }
		change := PreparedFile{Kind: op.Kind, Path: op.Path, Before: before}
		switch op.Kind {
		case "add":
			change.After = op.New
		case "update":
			if !exists {
				reject("FS_NOT_FOUND")
				continue
			}
			lines := strings.Split(before, "\n")
			at := FindLine(lines, op.Old, 0, op.End)
			if at < 0 {
				reject("FS_PATCH_MISMATCH")
				continue
			}
			lines[at] = op.New
			change.After = strings.Join(lines, "\n")
		case "delete":
			if !exists {
				reject("FS_NOT_FOUND")
				continue
			}
		default:
			reject("PATCH_SYNTAX")
			continue
		}
		ready = append(ready, change)
		if op.Kind == "delete" {
			delete(draft, op.Path)
		} else {
			draft[op.Path] = change.After
		}
	}
	if len(problems) > 0 {
		return nil, problems
	}
	return ready, nil
}
