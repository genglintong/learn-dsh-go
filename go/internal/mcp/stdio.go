package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"dsh-lesson/internal/credentials"
)

// A single reader owns stdout. Replies may arrive in a different order
// than requests; notifications and server pings have no waiting caller.
type stdio struct {
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	mu        sync.Mutex
	waiting   map[int64]chan frame
	writeLock sync.Mutex
	stop      sync.Once
	done      chan struct{}
	timeout   time.Duration
}

func environment(extra map[string]string) []string {
	allow := []string{"HOME", "PATH", "SHELL", "LANG", "TERM", "USER", "TMPDIR"}
	if runtime.GOOS == "windows" {
		allow = append(allow, "APPDATA", "LOCALAPPDATA", "PROGRAMFILES", "SYSTEMROOT", "TEMP", "TMP", "USERPROFILE", "PATHEXT", "WINDIR")
	}
	values := []string{}
	for _, k := range allow {
		if credentials.PrivateName(k, os.Getenv("DSH_MODEL_KEY_REFS")) {
			continue
		}
		if _, present := extra[k]; present {
			continue
		}
		if v, ok := os.LookupEnv(k); ok && !strings.HasPrefix(v, "()") {
			values = append(values, k+"="+v)
		}
	}
	for k, v := range extra {
		values = append(values, k+"="+v)
	}
	return values
}
func startChild(c *client, cfg Config) (transport, error) {
	cmd := exec.Command(cfg.Command, cfg.Args...)
	cmd.Env = environment(cfg.Env)
	cmd.Dir = cfg.Dir
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, errClosed
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return nil, errClosed
	}
	if cmd.Start() != nil {
		stdin.Close()
		stdout.Close()
		return nil, errClosed
	}
	s := &stdio{cmd: cmd, stdin: stdin, waiting: map[int64]chan frame{}, done: c.closed, timeout: ms(cfg.Close)}
	go s.read(c, stdout)
	return s, nil
}
func (s *stdio) read(c *client, stdout io.ReadCloser) {
	defer close(s.done)
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 4096), maxFrame)
	for scanner.Scan() {
		f, err := decode(scanner.Bytes())
		if err != nil {
			continue
		}
		if f.Method != "" {
			if f.ID == 0 {
				c.notify(f.Method)
				continue
			}
			answer := fields{"id": f.ID, "jsonrpc": "2.0"}
			if f.Method == "ping" {
				answer["result"] = fields{}
			} else {
				answer["error"] = &rpcError{-32601, "Method not found"}
			}
			go s.write(answer)
			continue
		}
		s.mu.Lock()
		ch := s.waiting[f.ID]
		delete(s.waiting, f.ID)
		s.mu.Unlock()
		if ch != nil {
			ch <- f
		}
	}
	stdout.Close()
	if scanner.Err() != nil {
		_ = s.cmd.Process.Kill()
	}
	_ = s.cmd.Wait()
}
func (s *stdio) write(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return errInvalid
	}
	s.writeLock.Lock()
	defer s.writeLock.Unlock()
	if _, err = s.stdin.Write(append(data, '\n')); err != nil {
		return errClosed
	}
	return nil
}
func (s *stdio) exchange(ctx context.Context, req request) (fields, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	reply := make(chan frame, 1)
	if req.ID != 0 {
		s.mu.Lock()
		s.waiting[req.ID] = reply
		s.mu.Unlock()
		defer func() { s.mu.Lock(); delete(s.waiting, req.ID); s.mu.Unlock() }()
	}
	written := make(chan error, 1)
	go func() { written <- s.write(req) }()
	select {
	case err := <-written:
		if err != nil || req.ID == 0 {
			return nil, err
		}
	case <-ctx.Done():
		_ = s.cmd.Process.Kill()
		return nil, ctx.Err()
	case <-s.done:
		return nil, errClosed
	}
	select {
	case f := <-reply:
		return f.unpack(req.ID)
	case <-ctx.Done():
		go s.write(request{"2.0", 0, "notifications/cancelled", fields{"requestId": req.ID}})
		return nil, ctx.Err()
	case <-s.done:
		select {
		case f := <-reply:
			return f.unpack(req.ID)
		default:
			return nil, errClosed
		}
	}
}
func (s *stdio) close() {
	s.stop.Do(func() {
		timer := time.AfterFunc(s.timeout, func() { _ = s.cmd.Process.Kill() })
		defer timer.Stop()
		_ = s.stdin.Close()
		<-s.done
	})
}
