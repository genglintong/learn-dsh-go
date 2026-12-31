package sessionexport

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestExportFlushOrder(t *testing.T) {
	root := t.TempDir()
	write := func(id, body string) {
		dir := filepath.Join(root, "demo", id)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		extra := ""
		if id != "top" {
			extra = `,"origin":"subagent","parentSession":"top"`
		}
		rows := fmt.Sprintf(`{"type":"session","version":4,"id":%q,"isSeeded":false,"createdAt":1,"cwd":"/demo"%s}
{"type":"session/title","time":2,"seq":0,"data":{"title":%q,"messageSeqs":[],"source":{"kind":"user"}}}
`, id, extra, body)
		if err := os.WriteFile(filepath.Join(dir, LogName), []byte(rows), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("child", "before")
	var order []string
	s := Source{Root: root, Compression: "none", Flush: func(ctx context.Context, id string) error {
		order = append(order, id)
		write(id, "fresh "+id)
		return nil
	}}
	ctx := t.Context()
	if page, err := s.Read(ctx, "top", false); err != nil || page != nil || len(order) != 0 {
		t.Fatal("unexpected flush", err)
	}
	snap, err := s.Read(ctx, "top", true)
	if err != nil || snap == nil {
		t.Fatal("missing flushed session", err)
	}
	var buf bytes.Buffer
	if err := s.WriteZip(ctx, &buf, snap, true); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(order, []string{"top", "child"}) {
		t.Fatal("wrong flush order", order)
	}
	reader, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil || len(reader.File) != 2 {
		t.Fatal("not a complete archive", err)
	}
	for i, entry := range reader.File {
		f, err := entry.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(f)
		f.Close()
		if err != nil || !bytes.Contains(data, []byte("fresh "+order[i])) {
			t.Fatal("stale data", err)
		}
	}
	expected := errors.New("flush failed")
	s.Flush = func(context.Context, string) error { return expected }
	buf.Reset()
	if err := s.WriteZip(ctx, &buf, snap, true); !errors.Is(err, expected) {
		t.Fatal(err)
	}
	if _, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len())); err == nil {
		t.Fatal("partial archive committed")
	}
}

type cancelSink struct {
	cancel context.CancelFunc
	count  int
}

func (s *cancelSink) Write(p []byte) (int, error) { s.count += len(p); s.cancel(); return len(p), nil }
func TestStopAfterConsumerCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	sink := &cancelSink{cancel: cancel}
	err := copyFile(ctx, sink, strings.NewReader(strings.Repeat("x", 150000)), "invalid", 150000)
	if !errors.Is(err, context.Canceled) || sink.count != 64<<10 {
		t.Fatal(sink.count, err)
	}
}
func TestStopAfterFlushCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	src := Source{Root: t.TempDir(), Compression: "none", Flush: func(context.Context, string) error { cancel(); return nil }}
	if _, err := src.Read(ctx, "top", true); !errors.Is(err, context.Canceled) {
		t.Fatal("continued after owner cancelled", err)
	}
}
