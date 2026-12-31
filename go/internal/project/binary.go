package project

import (
	"context"
	"fmt"
	"io"
	"os"

	"dsh-lesson/harness"
)

// SnapshotBinary grants a bounded byte copy, never the ability to re-open a
// model-supplied path from a subprocess. This is not an edit observation.
func SnapshotBinary(ctx context.Context, access Access, input string, limit int64) (string, []byte, *harness.ToolOutput) {
	t, err := resolve(access, input, false)
	if err != nil {
		out := fileFailure(err, "read", input)
		return "", nil, &out
	}
	defer t.root.Close()
	bad := func(code harness.Code, reason string) (string, []byte, *harness.ToolOutput) {
		out := fail(code, fmt.Sprintf("cannot read \"%s\": %s", t.path, reason))
		return t.path, nil, &out
	}
	if t.info == nil {
		return bad("FS_NOT_FOUND", "not found")
	}
	if !t.info.Mode().IsRegular() {
		return bad("FS_NOT_REGULAR_FILE", "not a regular file")
	}
	if t.info.Size() > limit {
		return bad("FS_TOO_LARGE", "file exceeds the input size limit")
	}
	file, err := t.root.Open(t.name)
	if err != nil {
		return bad("FS_IO", "filesystem operation failed")
	}
	defer file.Close()
	same := func() bool {
		opened, e := file.Stat()
		current, f := t.root.Lstat(t.name)
		return e == nil && f == nil && os.SameFile(t.info, opened) && sameVersion(opened, t.info) && sameVersion(opened, current)
	}
	if !same() {
		return bad("FS_STALE_VERSION", "file changed since it was read")
	}
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if ctx.Err() != nil {
		out := interrupted()
		return t.path, nil, &out
	}
	if err != nil {
		return bad("FS_IO", "filesystem operation failed")
	}
	if !same() || int64(len(data)) != t.info.Size() {
		return bad("FS_STALE_VERSION", "file changed since it was read")
	}
	return t.path, data, nil
}
