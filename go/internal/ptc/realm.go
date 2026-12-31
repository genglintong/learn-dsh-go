package ptc

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"slices"

	"dsh-lesson/harness"
	"github.com/fastschema/qjs"
)

//go:embed guest.js
var bootstrap string

// A realm never receives a filesystem, environment variables, RPC handles,
// or pointers into the Go runtime. Messages are ordinary, checked JSON.
type realm struct {
	runtime *qjs.Runtime
	cancel  context.CancelFunc
	control *qjs.Value
	keys    []string
	images  map[string]*harness.ImageRef
}
type frame struct {
	Done      bool
	Error     string
	Queue     []Call
	Output    []chunk
	Truncated bool
	Keys      []string
}

var broken = errors.New("program environment unavailable")

func newRealm(cfg Config) (*realm, error) {
	ctx, cancel := context.WithCancel(context.Background())
	vm, err := qjs.New(qjs.Option{Context: ctx, CloseOnContextDone: true, DisableFilesystem: true, Stdout: io.Discard, Stderr: io.Discard, MemoryLimit: min(256, max(8, cfg.MemoryMB)) << 20, MaxStackSize: 512 << 10})
	if err != nil {
		cancel()
		return nil, broken
	}
	control, err := vm.Eval("guest.js", qjs.Code(bootstrap))
	if err != nil {
		vm.Close()
		cancel()
		return nil, broken
	}
	return &realm{runtime: vm, cancel: cancel, control: control, images: map[string]*harness.ImageRef{}}, nil
}
func (r *realm) close() {
	if r != nil {
		r.runtime.Close()
		r.cancel()
	}
}
func size(v any) int { data, _ := json.Marshal(v); return len(data) }

func (r *realm) invoke(method string, payload any, body *qjs.Value) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return broken
	}
	scope := r.runtime.Context()
	value := scope.NewString(string(data))
	defer value.Free()
	args := []*qjs.Value{value}
	if body != nil {
		args = []*qjs.Value{body, value}
	}
	result, err := r.control.InvokeJS(method, args...)
	if err != nil {
		return broken
	}
	result.Free()
	// The wrapper always returns undefined, never the pending program promise.
	// Drain ready microtasks, but leave unfulfilled tool calls for the host.
	done, err := r.runtime.Eval("tick.js", qjs.Code("void 0"))
	if err != nil {
		return broken
	}
	done.Free()
	return nil
}
func (r *realm) start(p program, names []string, cfg Config) error {
	body, err := r.runtime.Eval("program.js", qjs.Code(p.source))
	if err != nil {
		return errors.New("SyntaxError: invalid program")
	}
	defer body.Free()
	if p.inherited == nil {
		p.inherited = []string{}
	}
	if names == nil {
		names = []string{}
	}
	return r.invoke("start", map[string]any{"names": names, "keys": p.inherited, "limit": cfg.MaxOutputBytes + 1, "cap": cfg.Pending}, body)
}
func retainedKeys(declared, received []string) ([]string, bool) {
	allowed := make(map[string]bool, len(declared))
	for _, k := range declared {
		allowed[k] = true
	}
	for _, k := range received {
		if !allowed[k] {
			return nil, false
		}
		delete(allowed, k)
	}
	return slices.Clone(received), true
}

func (r *realm) poll(limit int, p program) (frame, error) {
	value, err := r.control.InvokeJS("poll")
	if err != nil {
		return frame{}, broken
	}
	defer value.Free()
	text := value.String()
	var f frame
	if len(text) > limit || json.Unmarshal([]byte(text), &f) != nil {
		return f, broken
	}
	if f.Done {
		// Never treat a guest-supplied string as an identifier in the next source.
		next, ok := retainedKeys(p.names, f.Keys)
		if !ok {
			return f, broken
		}
		r.keys = next
		ret, err := r.control.InvokeJS("release")
		if err != nil {
			return f, broken
		}
		ret.Free()
	}
	return f, nil
}
