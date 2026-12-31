package main

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"dsh-lesson/internal/exercise"
)

func TestIsolationBoundary(t *testing.T) {
	imp := importer.Default()
	if !isolatedPair(imp, []byte("package learn\ntype Quote struct{N int}\nfunc Add(v Quote)int{return v.N}"), []byte(`package learn
import "testing"
func Test123Price(t *testing.T){if Add(Quote{N:1})!=2{t.Fatal("add")}}`), "Add", "123") {
		t.Fatal("local type should be independent")
	}
	for _, c := range []struct {
		body    string
		allowed bool
	}{
		{"return n+1", true}, {"return double(n)", false}, {"return len(earlier)", false},
	} {
		starter := []byte("package learn\nfunc Add(n int)int{" + c.body + "}")
		check := []byte(`package learn
import "testing"
func Test123Plus(t *testing.T){if Add(1)!=2{t.Fatal("add")}}`)
		if isolatedPair(imp, starter, check, "Add", "123") != c.allowed {
			t.Fatal(c.body)
		}
	}
	starter := []byte(`package learn
func Add(n int)int{return 0}`)
	for _, src := range []string{
		`import "testing"
func Test123Plus(t *testing.T){earlier(t)}`,
		`import "testing"
func Test1234Plus(t *testing.T){_ = Add(1)}`,
		`import "testing"
func Test123Plus(t *testing.T){_ = Add(1)}
func init(){}`,
		`import . "example.invalid/helper"
func Test123Plus(t *T){_ = Add(1)}`,
	} {
		if isolatedPair(imp, starter, []byte("package learn\n"+src), "Add", "123") {
			t.Fatal("unsafe grouping")
		}
	}
}

// Isolated pairs can be linked together once. A pair must be self-contained:
// one function, only its own tests, and no reference to other chapters. A
// conservative rejection only makes that chapter use its own overlay.
func isolatedPair(imp types.Importer, starter, check []byte, fn, id string) bool {
	files := token.NewFileSet()
	var pair []*ast.File
	for i, data := range [][]byte{starter, check} {
		f, err := parser.ParseFile(files, []string{"starter.go", "starter_test.go"}[i], data, parser.SkipObjectResolution)
		if err != nil || f.Name.Name != "learn" {
			return false
		}
		pair = append(pair, f)
		for _, spec := range f.Imports {
			if spec.Name != nil {
				return false
			}
			path, e := strconv.Unquote(spec.Path.Value)
			if e != nil {
				return false
			}
			switch path {
			case "testing", "slices", "strings", "fmt", "reflect", "math", "maps", "errors", "strconv", "bytes", "sort":
				// These standard-library packages do not import any course code.
			default:
				return false
			}
		}
		count := 0
		for _, d := range f.Decls {
			switch decl := d.(type) {
			case *ast.GenDecl:
				if decl.Tok != token.IMPORT && decl.Tok != token.TYPE {
					return false
				}
			case *ast.FuncDecl:
				name := decl.Name.Name
				if decl.Recv != nil {
					return false
				}
				if i == 0 {
					if name != fn || name == "init" || name == "main" || types.Universe.Lookup(name) != nil {
						return false
					}
				} else {
					suffix, ok := strings.CutPrefix(name, "Test"+id)
					if !ok || len(suffix) > 0 && suffix[0] >= '0' && suffix[0] <= '9' {
						return false
					}
				}
				count++
			default:
				return false
			}
		}
		if count == 0 {
			return false
		}
	}
	config := types.Config{Importer: imp}
	_, err := config.Check("lesson.invalid/pair", files, pair, nil)
	return err == nil
}

type independentStarters struct {
	bin    string
	code   map[string][]byte
	checks map[string][]byte
}

func buildIndependent(t *testing.T, src string) independentStarters {
	t.Helper()
	group := independentStarters{code: make(map[string][]byte), checks: make(map[string][]byte)}
	if testing.Short() {
		return group
	}
	dir := t.TempDir()
	imp := importer.Default()
	for i, ex := range exercise.Chapters {
		id := fmt.Sprintf("%02d", i+1)
		base := id + "_" + ex.Name
		source, e := os.ReadFile(filepath.Join(src, base+".go"))
		if e != nil {
			t.Fatal(e)
		}
		code, e := ex.Starter(source)
		if e != nil {
			t.Fatal(e)
		}
		check, e := os.ReadFile(filepath.Join(src, base+"_test.go"))
		if e != nil {
			t.Fatal(e)
		}
		if !isolatedPair(imp, code, check, ex.Function, id) {
			continue
		}
		group.code[id] = code
		group.checks[id] = check
		for name, data := range map[string][]byte{base + ".go": code, base + "_test.go": check} {
			if e = os.WriteFile(filepath.Join(dir, name), data, 0600); e != nil {
				t.Fatal(e)
			}
		}
	}
	if len(group.code) == 0 {
		return group
	}
	// Use a temporary module so a long book cannot exceed Windows argv limits.
	if e := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module lesson.invalid/starters\n\ngo 1.25.0\n"), 0600); e != nil {
		t.Fatal(e)
	}
	group.bin = filepath.Join(dir, "starts.test")
	if runtime.GOOS == "windows" {
		group.bin += ".exe"
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "-c", "-o", group.bin, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("compile isolated exercises: %v\n%s", e, out)
	}
	t.Logf("shared build for %d independent starters; %d isolated overlays", len(group.code), len(exercise.Chapters)-len(group.code))
	return group
}

func (group independentStarters) check(t *testing.T, id string, code []byte, dir, testFile string) bool {
	t.Helper()
	expected, ok := group.code[id]
	if !ok {
		return false
	}
	check, err := os.ReadFile(testFile)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(code, expected) || !bytes.Equal(group.checks[id], check) {
		t.Fatalf("generated starter %s changed after compilation", id)
	}
	// Run separately even when the machine code is shared. A panic, a missing
	// test or an unexpected pass is always a failure for that exact chapter.
	cmd := exec.CommandContext(t.Context(), group.bin, "-test.run=^Test"+id+"([^0-9]|$)")
	cmd.Dir = dir
	out, e := cmd.CombinedOutput()
	if e == nil || !bytes.Contains(out, []byte("--- FAIL: Test"+id)) || bytes.Contains(out, []byte("panic:")) {
		t.Fatalf("starter %s must reach its own failing assertion: %v\n%s", id, e, out)
	}
	return true
}
