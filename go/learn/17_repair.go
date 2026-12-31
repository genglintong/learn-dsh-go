package learn

import (
	"context"
	"dsh-lesson/harness"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

var ErrUnverified = errors.New("repair did not pass the independent Go test")

const broken = "package price\n\nfunc Total(q int) int { return q + 7 }\n"
const fixed = "package price\n\nfunc Total(q int) int { return q * 7 }\n"
const priceTest = `package price
import "testing"
func TestPrice(t *testing.T) {
 for _,q:=range []int{1,3,100} {
  if Total(q)!=7*q { t.Fatal("wrong price") }
 }
}
`

// CheckPrice runs a real compiler, but never on arbitrary model output.
// These two literal programs are the complete executable allowlist.
func CheckPrice(ctx context.Context, source string) (bool, error) {
	if source != broken && source != fixed {
		return false, errors.New("source outside exercise")
	}
	dir, err := os.MkdirTemp("", "dsh-price-")
	if err != nil {
		return false, err
	}
	defer os.RemoveAll(dir)
	for name, body := range map[string]string{"price.go": source, "price_test.go": priceTest} {
		if err = os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			return false, err
		}
	}
	cmd := exec.CommandContext(ctx, "go", "test", "-count=1", "price.go", "price_test.go")
	cmd.Dir = dir
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), "GOENV=off", "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=local", "CGO_ENABLED=0"}
	data, err := cmd.CombinedOutput()
	if err == nil {
		return true, nil
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	if strings.Contains(string(data), "wrong price") {
		return false, nil
	}
	return false, fmt.Errorf("go test failed to run: %w", err)
}

// Repair grants a model read/edit on a synthetic file. Even a successful
// turn is only a candidate repair until the host has run the checker.
func Repair(ctx context.Context, model harness.Model, prompt string, observe harness.Observer) error {
	w := harness.NewWorkbench()
	check := func() (bool, error) { src, _ := w.Source("price.go"); return CheckPrice(ctx, src) }
	ok, err := check()
	if err != nil {
		return err
	}
	if ok {
		return errors.New("fixture must fail before editing")
	}
	tools := slices.DeleteFunc(w.Tools(), func(t harness.Tool) bool { return t.Definition.Function.Name == "write" })
	reg, err := harness.NewSDKRegistry("", tools...)
	if err != nil {
		return err
	}
	app := harness.App{Registry: reg, Model: model, Rounds: 6}
	turn := harness.SDKTurn{BeforeTool: EditGate(func(_ context.Context, path string) bool { return path == "price.go" })}
	if observe != nil {
		turn.Observe = func(e harness.Event, _ int) error { return observe(e) }
	}
	if _, err = app.RunSDKObserved(ctx, prompt, "demo", turn); err != nil {
		return err
	}
	ok, err = check()
	if err != nil {
		return err
	}
	if !ok {
		return ErrUnverified
	}
	return nil
}
