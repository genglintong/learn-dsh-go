package sessionexport

import (
	"archive/zip"
	"compress/flate"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"unicode/utf16"

	"dsh-lesson/internal/sessionquery"
)

const LogName = "session.v4.jsonl"

var invalid = errors.New("invalid export")

type Source struct {
	Root, Compression, AttachmentHome string
	IncludePath                       bool
	Level                             int
	Flush                             func(context.Context, string) error
}

func (s Source) Read(ctx context.Context, id string, flush bool) (*sessionquery.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if flush && s.Flush != nil {
		if err := s.Flush(ctx, id); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	snap, err := sessionquery.Stored(ctx, s.Root, s.Compression, id)
	if err == nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	return snap, err
}

func Segment(id string) string {
	var out strings.Builder
	for _, c := range utf16.Encode([]rune(id)) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
			out.WriteByte(byte(c))
		} else {
			out.WriteByte('_')
		}
	}
	return out.String()
}
func Filename(id string) string { return "dsh-session-" + Segment(id) + ".zip" }

// Header selects portable fields. Recovery metadata and the physical storage
// location must not leak into a V4 header.
func Header(meta Object) Object {
	out := Object{"type": "session", "delegationDepth": 0}
	for _, key := range []string{"version", "id", "createdAt", "cwd", "parentSession", "isSeeded", "origin", "delegationDepth", "agentPreset"} {
		if v, ok := meta[key]; ok && v != nil {
			out[key] = v
		}
	}
	return out
}

func walkSubagents(nodes []Object, root string, visit func(string) error) error {
	seen := map[string]bool{root: true}
	todo := [][]Object{nodes}
	for len(todo) > 0 {
		i := len(todo) - 1
		if len(todo[i]) == 0 {
			todo = todo[:i]
			continue
		}
		row := todo[i][0]
		todo[i] = todo[i][1:]
		head := obj(obj(row["session"])["header"])
		id := text(head["id"])
		if id == "" || seen[id] || head["origin"] != "subagent" {
			continue
		}
		seen[id] = true
		if err := visit(id); err != nil {
			return err
		}
		children, _ := row["descendants"].([]Object)
		todo = append(todo, children)
	}
	return nil
}

type archive struct {
	ctx    context.Context
	writer *zip.Writer
	names  map[string]bool
	refs   references
}

func (a *archive) entry(name string) (io.Writer, error) {
	if err := a.ctx.Err(); err != nil {
		return nil, err
	}
	if a.names[name] || len(name) > 65535 {
		return nil, invalid
	}
	a.names[name] = true
	return a.writer.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
}
func (a *archive) log(name string, snap *sessionquery.Snapshot) error {
	if snap == nil {
		return invalid
	}
	w, err := a.entry(name)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(Header(snap.Header)); err != nil {
		return err
	}
	for _, e := range snap.Committed() {
		if err := a.ctx.Err(); err != nil {
			return err
		}
		if err := encoder.Encode(e); err != nil {
			return err
		}
		a.refs.event(e)
	}
	return nil
}

// WriteZip finishes the central directory only after every entry succeeded.
// A corrupt object aborts the stream instead of publishing a valid partial ZIP.
func (s Source) WriteZip(ctx context.Context, w io.Writer, root *sessionquery.Snapshot, descendants bool) error {
	if root == nil || s.Level < 0 || s.Level > 9 {
		return invalid
	}
	archiveWriter := zip.NewWriter(w)
	archiveWriter.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, s.Level) })
	a := archive{ctx: ctx, writer: archiveWriter, names: make(map[string]bool)}
	if err := a.log(LogName, root); err != nil {
		return err
	}
	if descendants {
		nodes, err := sessionquery.StoredTree(ctx, s.Root, s.Compression, root.ID())
		if err != nil {
			return err
		}
		err = walkSubagents(nodes, root.ID(), func(id string) error {
			snapshot, err := s.Read(ctx, id, true)
			if err != nil {
				return err
			}
			return a.log("subagents/"+Segment(id)+"/"+LogName, snapshot)
		})
		if err != nil {
			return err
		}
	}
	if err := a.attachments(s.AttachmentHome); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return archiveWriter.Close()
}
