package learn

import "path/filepath"

// InstructionDirs asks for exactly one path at a time. The supplied lookup
// lets a test distinguish "not found" from "failed to inspect".
func InstructionDirs(cwd string, hasMarker func(string) (bool, error)) ([]string, error) {
	cwd = filepath.Clean(cwd)
	var upward []string
	for dir := cwd; ; dir = filepath.Dir(dir) {
		upward = append(upward, dir)
		found, err := hasMarker(filepath.Join(dir, ".git"))
		if err != nil {
			return nil, err
		}
		if found {
			break
		}
		if filepath.Dir(dir) == dir {
			return []string{cwd}, nil
		}
	}
	out := make([]string, len(upward))
	for i, dir := range upward {
		out[len(out)-1-i] = dir
	}
	return out, nil
}
