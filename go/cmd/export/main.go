// Command export reads an explicit directory of stored sessions. It never
// loads credentials or guesses a session from the current user's home.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	export "dsh-lesson/internal/sessionexport"
)

func main() {
	if err := run(); err != nil {
		message := "SESSION_EXPORT_FAILED"
		if errors.Is(err, os.ErrExist) {
			message = "SESSION_EXPORT_DESTINATION_EXISTS"
		}
		if errors.Is(err, badConfig) {
			message = "SESSION_EXPORT_INVALID_CONFIG"
		}
		fmt.Fprintln(os.Stderr, message)
		os.Exit(1)
	}
}

var badConfig = errors.New("invalid export configuration")

func run() error {
	var src export.Source
	flag.StringVar(&src.Root, "root", "", "explicit V4 sessions directory")
	flag.StringVar(&src.AttachmentHome, "attachment-home", "", "optional root containing attachments/v1")
	flag.StringVar(&src.Compression, "compression", "none", "none or zstd")
	flag.BoolVar(&src.IncludePath, "include-path", false, "include local log path in Markdown")
	flag.IntVar(&src.Level, "level", 6, "ZIP DEFLATE level 0 through 9")
	server := flag.Bool("serve", false, "serve on a random loopback port until stdin closes")
	id := flag.String("id", "", "stored session id")
	out := flag.String("out", "", "new file only")
	format := flag.String("format", "markdown", "markdown or zip")
	descendants := flag.Bool("descendants", false, "include nested subagent logs in zip")
	demo := flag.Bool("demo", false, "use only the synthetic demo session")
	flag.Parse()
	if flag.NArg() != 0 || src.Level < 0 || src.Level > 9 || (src.Compression != "none" && src.Compression != "zstd") || (*format != "markdown" && *format != "zip") {
		return badConfig
	}
	if *demo {
		if src.Root != "" || src.AttachmentHome != "" || *id != "" || src.Compression != "none" || src.IncludePath {
			return badConfig
		}
		dir, err := os.MkdirTemp("", "dsh-export-demo-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		if err = demoFiles(dir); err != nil {
			return err
		}
		src.Root = dir
		if !*server {
			*id = "alpha"
		}
	}
	if src.Root == "" {
		return badConfig
	}
	for _, path := range []*string{&src.Root, &src.AttachmentHome} {
		if *path == "" {
			continue
		}
		p, err := filepath.Abs(*path)
		if err != nil {
			return badConfig
		}
		info, err := os.Lstat(p)
		if err != nil || !info.IsDir() {
			return badConfig
		}
		*path = p
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	if *server {
		if *out != "" || *id != "" || *descendants || *format != "markdown" {
			return badConfig
		}
		return serve(ctx, src)
	}
	if *out == "" || *id == "" || *descendants && *format != "zip" {
		return badConfig
	}
	item := export.Selection{ID: *id, Archive: *format == "zip", Descendants: *descendants}
	snap, err := src.Read(ctx, *id, item.Archive)
	if err != nil {
		return err
	}
	if snap == nil {
		return os.ErrNotExist
	}
	return publish(*out, func(w io.Writer) error { return src.Write(ctx, w, item, snap) })
}

func publish(path string, write func(io.Writer) error) error {
	file, err := os.CreateTemp(filepath.Dir(path), ".dsh-export-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := write(file); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Link(file.Name(), path)
}

func serve(ctx context.Context, src export.Source) error {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	server := http.Server{Handler: src, ReadHeaderTimeout: 5 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16384}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	fmt.Println(listener.Addr().(*net.TCPAddr).Port)
	closed := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, os.Stdin); close(closed) }()
	select {
	case <-ctx.Done():
	case <-closed:
	case err := <-done:
		return err
	}
	if err = server.Close(); err != nil {
		return err
	}
	if err = <-done; err != http.ErrServerClosed {
		return err
	}
	return nil
}

func demoFiles(root string) error {
	dir := filepath.Join(root, "--demo--", "alpha")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, export.LogName), []byte(`{"type":"session","id":"alpha","version":4,"createdAt":1,"cwd":"/demo","isSeeded":false,"delegationDepth":0}
{"type":"user/message","time":2,"seq":0,"surfaceOp":"append","data":{"id":"line-0","role":"user","source":{"kind":"user"},"content":[{"type":"text","text":"6 × 7 = 42"}]}}
{"type":"feedback/record","time":3,"seq":1,"data":{"category":"task-result"}}
`), 0600)
}
