package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"dsh-lesson/internal/atomicwrite"
)

type runRecord struct {
	PID     int   `json:"pid"`
	Grouped *bool `json:"grouped"`
}

func (m *Manager) packageHome() (string, error) {
	path := m.userFile(".plugin-manager")
	if e := os.Mkdir(path, 0700); e != nil && !errors.Is(e, os.ErrExist) {
		return "", ErrManifest
	}
	info, e := os.Lstat(path)
	if e != nil || !info.IsDir() {
		return "", ErrManifest
	}
	return path, nil
}
func previousRun(path string) error {
	raw, e := optionalFile(path, 4096)
	if e != nil {
		return ErrUnavailable
	}
	if raw == nil {
		return nil
	}
	var r runRecord
	if json.Unmarshal(raw, &r) != nil || r.PID <= 0 || r.PID > 1<<31-1 || r.Grouped == nil {
		return ErrUnavailable
	}
	// Only observe untrusted recorded process identifiers. Never signal them.
	if packageRunAlive(r.PID, *r.Grouped) {
		return ErrUnavailable
	}
	return os.Remove(path)
}

type tailBuffer struct {
	limit     int
	data      []byte
	truncated bool
}

func (b *tailBuffer) add(v []byte) {
	if len(v) > b.limit {
		v = v[len(v)-b.limit:]
		b.truncated = true
	}
	if n := len(b.data) + len(v) - b.limit; n > 0 {
		b.data = slices.Delete(b.data, 0, n)
		b.truncated = true
	}
	b.data = append(b.data, v...)
}

type packageStreams struct {
	mu                 sync.Mutex
	out, err, combined tailBuffer
	activity           chan struct{}
}
type outputSink func([]byte) (int, error)

func (w outputSink) Write(data []byte) (int, error) { return w(data) }
func (b *packageStreams) sink(stream *tailBuffer, live io.Writer) io.Writer {
	return outputSink(func(chunk []byte) (int, error) {
		b.mu.Lock()
		defer b.mu.Unlock()
		stream.add(chunk)
		b.combined.add(chunk)
		select {
		case b.activity <- struct{}{}:
		default:
		}
		// The two streams may share a destination (e.g. a terminal buffer).
		// Serialize the original chunk, never the possibly truncated tail.
		if live != nil {
			return live.Write(chunk)
		}
		return len(chunk), nil
	})
}

type commandOutput struct {
	PackageResult
	stdout, stderr, log string
}

func (m *Manager) invokePackage(ctx context.Context, mutate bool, args ...string) (commandOutput, error) {
	return m.runPackage(ctx, mutate, nil, nil, args...)
}

// Only a host CLI can attach writers. Lookups, recovery and manager RPCs
// retain their bounded in-memory results without printing process output.
func (m *Manager) runPackage(ctx context.Context, mutate bool, outWriter, errWriter io.Writer, args ...string) (commandOutput, error) {
	p := m.opts.Packages
	if p == nil || m.packages.ctx.Err() != nil {
		return commandOutput{}, ErrUnavailable
	}
	home, e := m.packageHome()
	if e != nil {
		return commandOutput{}, e
	}
	runfile := filepath.Join(home, "run.json")
	if mutate {
		if e := previousRun(runfile); e != nil {
			return commandOutput{}, e
		}
	}
	if ctx.Err() != nil {
		return commandOutput{}, ctx.Err()
	}
	cfg := p.LookupTimeout
	limit := 4 << 20
	if mutate {
		cfg = p.IdleTimeout
		limit = p.OutputBytes
	}
	streams := packageStreams{activity: make(chan struct{}, 1)}
	streams.out.limit, streams.err.limit, streams.combined.limit = limit, limit, limit
	commandCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(m.packages.ctx, cancel)
	defer stop()
	cmd := exec.CommandContext(commandCtx, p.Command, append(slices.Clone(p.Args), args...)...)
	cmd.Dir = m.opts.Dir
	// Never inherit account, proxy, package manager or model credentials.
	cmd.Env = []string{"HOME=" + home, "USERPROFILE=" + home, "PATH=" + filepath.Dir(p.Command) + string(os.PathListSeparator) + "/usr/bin:/bin", "LANG=C", "CI=true", "NO_UPDATE_NOTIFIER=1", "COREPACK_ENABLE_DOWNLOAD_PROMPT=0", "npm_config_ignore_scripts=true"}
	if root := os.Getenv("SystemRoot"); root != "" {
		cmd.Env = append(cmd.Env, "SystemRoot="+root)
	}
	cmd.Stdout = streams.sink(&streams.out, outWriter)
	cmd.Stderr = streams.sink(&streams.err, errWriter)
	cmd.WaitDelay = 2 * time.Second
	grouped := packageGroup(cmd)
	if err := cmd.Start(); err != nil {
		if commandCtx.Err() != nil {
			return commandOutput{}, commandCtx.Err()
		}
		return commandOutput{PackageResult: PackageResult{ExitCode: 127, Kind: ClassifyInstallFailure("", err, false)}}, nil
	}
	if mutate {
		record, _ := json.Marshal(runRecord{PID: cmd.Process.Pid, Grouped: &grouped})
		if e := atomicwrite.Publish(runfile, record); e != nil {
			cancel()
			_ = cmd.Wait()
			return commandOutput{}, e
		}
		defer os.Remove(runfile)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	timer := time.NewTimer(cfg)
	defer timer.Stop()
	timedOut := false
	var wait error
watch:
	for {
		select {
		case <-streams.activity:
			if mutate {
				timer.Reset(cfg)
			}
		case wait = <-done:
			break watch
		case <-timer.C:
			timedOut = true
			cancel()
			wait = <-done
			break watch
		case <-commandCtx.Done():
			<-done
			return commandOutput{}, commandCtx.Err()
		}
	}
	if ctx.Err() != nil {
		return commandOutput{}, ctx.Err()
	}
	if m.packages.ctx.Err() != nil {
		return commandOutput{}, context.Canceled
	}
	out := commandOutput{stdout: string(streams.out.data), stderr: string(streams.err.data), log: string(streams.combined.data)}
	out.Truncated = streams.combined.truncated || errors.Is(wait, exec.ErrWaitDelay)
	out.TimedOut = timedOut
	out.ExitCode = cmd.ProcessState.ExitCode()
	if out.ExitCode < 0 {
		out.ExitCode = 1
	}
	if !out.ok() {
		out.Kind = ClassifyInstallFailure(out.log, wait, timedOut)
	}
	return out, nil
}
func registryArgs(v *string) []string {
	if v == nil {
		return nil
	}
	return []string{"--registry=" + *v}
}
func (m *Manager) Registries(ctx context.Context) (Registries, error) {
	r, e := m.invokePackage(ctx, false, "config", "get", "registry")
	if e != nil {
		return Registries{}, e
	}
	config := m.opts.Packages
	info := Registries{Fallbacks: slices.Clone(config.Fallbacks)}
	if config.Registry != nil {
		v := *config.Registry
		info.Registry = &v
	}
	if r.ok() && !r.Truncated {
		value := strings.TrimSpace(r.stdout)
		last := strings.TrimSpace(value[strings.LastIndexByte(value, '\n')+1:])
		if uri, e := NormalizeRegistry(last); e == nil && !strings.ContainsAny(last, "\t ") {
			info.Resolved = &uri
		}
	}
	return info, nil
}
func (m *Manager) plan(ctx context.Context, requested ...*string) ([]*string, error) {
	if len(requested) > 1 {
		return nil, ErrRegistry
	}
	r, e := m.Registries(ctx)
	if e != nil {
		return nil, e
	}
	return r.Plan(requested...)
}
