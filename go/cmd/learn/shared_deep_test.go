package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"dsh-lesson/internal/exercise"
)

// Each process selects one starter. Other functions in the same package
// execute the reference bodies. Only a byte-for-byte, body-only change can
// share a binary. All other exercises take the ordinary go test -overlay path.
type bodyEdit struct {
	from, to int
	id       string
	body     []byte
}

func variantFor(original, starter []byte, function, id string) (bodyEdit, bool) {
	body := func(src []byte) (int, int, bool) {
		pos := token.NewFileSet()
		f, err := parser.ParseFile(pos, "variant.go", src, parser.SkipObjectResolution)
		if err != nil {
			return 0, 0, false
		}
		for _, decl := range f.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Name.Name == function && fn.Body != nil {
				return pos.PositionFor(fn.Body.Lbrace, false).Offset, pos.PositionFor(fn.Body.Rbrace, false).Offset + 1, true
			}
		}
		return 0, 0, false
	}
	left, right, ok := body(original)
	if !ok {
		return bodyEdit{}, false
	}
	start, end, ok := body(starter)
	if !ok || !bytes.Equal(original[:left], starter[:start]) || !bytes.Equal(original[right:], starter[end:]) {
		return bodyEdit{}, false
	}
	return bodyEdit{left, right, id, starter[start:end]}, true
}

func mergeVariants(src []byte, edits []bodyEdit) ([]byte, bool) {
	order := slices.Clone(edits)
	slices.SortFunc(order, func(a, b bodyEdit) int { return a.from - b.from })
	var out bytes.Buffer
	at := 0
	for _, edit := range order {
		if edit.from < at {
			return nil, false
		}
		out.Write(src[at:edit.from])
		// Preserve the braces on both paths. A missing return in either variant
		// must still be rejected by the Go compiler.
		fmt.Fprintf(&out, "{ if dshLessonStarterID == %q ", edit.id)
		out.Write(edit.body)
		out.WriteString(" else ")
		out.Write(src[edit.from:edit.to])
		out.WriteString(" }")
		at = edit.to
	}
	out.Write(src[at:])
	return out.Bytes(), true
}

type deepBinary struct {
	executable string
	inputs     map[string][]byte
}
type deepBuild func() (*deepBinary, error)

func deepBuilds(t *testing.T) map[string]deepBuild {
	t.Helper()
	out := map[string]deepBuild{}
	if testing.Short() || strings.Contains(flag.Lookup("test.run").Value.String(), "/") {
		return out
	}
	// Use the parent test's directory and context so a completed subtest
	// never deletes a binary still in use by its siblings.
	ctx, root := t.Context(), t.TempDir()
	for i := range exercise.Deep {
		pkg := exercise.DeepPackage(i)
		if out[pkg] == nil {
			out[pkg] = sync.OnceValues(func() (*deepBinary, error) {
				binary, err := buildDeepVariants(ctx, root, pkg)
				if binary != nil {
					t.Logf("shared deep build for %d starters in %s", len(binary.inputs), pkg)
				}
				return binary, err
			})
		}
	}
	return out
}

// The SDK test process starts another copy of itself with a deliberately
// clean environment. Compile those starters directly so the child sees the
// same code as the parent without inheriting any new environment variables.
func needsOwnBinary(test []byte) bool {
	for _, marker := range []string{"runIsolatedSDK(", "runLocalScenario(", "exec.Command", "os.Executable("} {
		if bytes.Contains(test, []byte(marker)) {
			return true
		}
	}
	return false
}

func buildDeepVariants(ctx context.Context, root, pkg string) (*deepBinary, error) {
	src, e := filepath.Abs("../../" + pkg)
	if e != nil {
		return nil, e
	}
	dst := filepath.Join(root, pkg)
	if e = os.MkdirAll(dst, 0700); e != nil {
		return nil, e
	}
	files := map[string][]bodyEdit{}
	inputs := map[string][]byte{}
	originals := map[string][]byte{}
	for i, ex := range exercise.Deep {
		if exercise.DeepPackage(i) != pkg {
			continue
		}
		id := fmt.Sprintf("%02d", i)
		check, err := os.ReadFile(filepath.Join(src, "deep"+id+"_test.go"))
		if err != nil || needsOwnBinary(check) {
			continue
		}
		path := filepath.Join(src, ex.Name+".go")
		raw := originals[path]
		if raw == nil {
			raw, e = os.ReadFile(path)
			if e != nil {
				return nil, e
			}
			originals[path] = raw
		}
		starter, e := ex.Starter(raw)
		if e != nil {
			return nil, e
		}
		if edit, ok := variantFor(raw, starter, ex.Function, id); ok {
			files[path] = append(files[path], edit)
			inputs[id] = starter
		}
	}
	replacements := map[string]string{}
	var packageName string
	for file, edits := range files {
		merged, ok := mergeVariants(originals[file], edits)
		if !ok {
			for _, edit := range edits {
				delete(inputs, edit.id)
			}
			continue
		}
		f, e := parser.ParseFile(token.NewFileSet(), file, merged, parser.PackageClauseOnly)
		if e != nil {
			return nil, e
		}
		packageName = f.Name.Name
		target := filepath.Join(dst, filepath.Base(file))
		if e = os.WriteFile(target, merged, 0600); e != nil {
			return nil, e
		}
		replacements[file] = target
	}
	if len(inputs) < 2 {
		return nil, nil
	}
	const selector = "zz_dsh_lesson_starter.go"
	target := filepath.Join(dst, selector)
	content := fmt.Sprintf("package %s\nimport \"os\"\nvar dshLessonStarterID = os.Getenv(\"DSH_LESSON_STARTER_ID\")\n", packageName)
	if e = os.WriteFile(target, []byte(content), 0600); e != nil {
		return nil, e
	}
	replacements[filepath.Join(src, selector)] = target
	config, e := json.Marshal(map[string]any{"Replace": replacements})
	if e != nil {
		return nil, e
	}
	overlay := filepath.Join(dst, "overlay.json")
	if e = os.WriteFile(overlay, config, 0600); e != nil {
		return nil, e
	}
	binary := filepath.Join(dst, "deep.test")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	cmd := exec.CommandContext(ctx, "go", "test", "-c", "-o", binary, "-overlay="+overlay, ".")
	cmd.Dir = src
	if result, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("compile variants of %s: %w\n%s", pkg, err, result)
	}
	return &deepBinary{binary, inputs}, nil
}

func starterCheck(t *testing.T, build deepBuild, id, pkg, src, dir string, starter []byte) *exec.Cmd {
	t.Helper()
	run := "^TestDeep" + id + "([^0-9]|$)"
	if build != nil {
		group, e := build()
		if e != nil {
			t.Fatal(e)
		}
		if group != nil && group.inputs[id] != nil {
			if !bytes.Equal(group.inputs[id], starter) {
				t.Fatal("starter changed between generation and compilation")
			}
			cmd := exec.CommandContext(t.Context(), group.executable, "-test.run="+run)
			cmd.Dir = src
			cmd.Env = append(os.Environ(), "DSH_LESSON_STARTER_ID="+id)
			return cmd
		}
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "-overlay="+filepath.Join(dir, "overlay.json"), "-run", run, "./"+pkg)
	cmd.Dir = "../.."
	return cmd
}
