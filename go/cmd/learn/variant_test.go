package main

import (
	"bytes"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDeepVariantBoundary(t *testing.T) {
	original := []byte("package local\nfunc Price(n int)int{return n+1}\nfunc Tax()int{return 3}")
	starter := []byte("package local\nfunc Price(n int)int{return 0}\nfunc Tax()int{return 3}")
	edit, ok := variantFor(original, starter, "Price", "40")
	if !ok {
		t.Fatal("a body-only edit should be eligible")
	}
	for _, other := range [][]byte{
		bytes.ReplaceAll(starter, []byte("return 3"), []byte("return 5")),
		bytes.ReplaceAll(starter, []byte("n int"), []byte("n uint")),
		bytes.ReplaceAll(starter, []byte("func Price"), []byte("import \"os\"\nfunc Price")),
		[]byte("package local\nfunc Price("),
	} {
		if _, ok := variantFor(original, other, "Price", "40"); ok {
			t.Fatal("only the target body may differ")
		}
	}
	if _, ok := mergeVariants(original, []bodyEdit{edit, edit}); ok {
		t.Fatal("two edits to the same body must compile separately")
	}
	next, ok := variantFor(original, bytes.ReplaceAll(original, []byte("return 3"), []byte("return 0")), "Tax", "41")
	if !ok {
		t.Fatal("second edit")
	}
	for _, edits := range [][]bodyEdit{{next, edit}, {edit, next}} {
		result, ok := mergeVariants(original, edits)
		if !ok || bytes.Count(result, []byte("return 0")) != 2 || !bytes.Contains(result, []byte("return n+1")) || !bytes.Contains(result, []byte("return 3")) {
			t.Fatal("lost a branch")
		}
		if _, e := parser.ParseFile(token.NewFileSet(), "merged.go", result, 0); e != nil {
			t.Fatal(e)
		}
	}
}

// Price calls Tax. A shared build must never use both stubs together.
func TestDeepVariantDispatch(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a throwaway package")
	}
	raw := []byte("package local\nfunc Price()int{return 7+Tax()}\nfunc Tax()int{return 3}\n")
	price, ok := variantFor(raw, bytes.ReplaceAll(raw, []byte("7+Tax()"), []byte("Tax()")), "Price", "25")
	if !ok {
		t.Fatal("price cannot share")
	}
	tax, ok := variantFor(raw, bytes.ReplaceAll(raw, []byte("return 3"), []byte("return 0")), "Tax", "26")
	if !ok {
		t.Fatal("tax cannot share")
	}
	body, ok := mergeVariants(raw, []bodyEdit{price, tax})
	if !ok {
		t.Fatal("unexpected overlap")
	}
	dir := t.TempDir()
	for name, data := range map[string]string{
		"go.mod":   "module example.invalid/shelf\n\ngo 1.25.0\n",
		"price.go": string(body),
		"check_test.go": `package local
import("os";"testing")
var dshLessonStarterID=os.Getenv("DSH_LESSON_STARTER_ID")
func TestPrice(t *testing.T){
 want:=map[string]int{"25":3,"26":7,"":10}[dshLessonStarterID]
 if Price()!=want{t.Fatalf("price %d, want %d",Price(),want)}
}`} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	target := filepath.Join(dir, "prices.test")
	if runtime.GOOS == "windows" {
		target += ".exe"
	}
	cmd := exec.CommandContext(t.Context(), "go", "test", "-c", "-o", target, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if data, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compile dispatch check: %s", data)
	}
	for _, id := range []string{"25", "26", "", "25"} {
		cmd = exec.CommandContext(t.Context(), target)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "DSH_LESSON_STARTER_ID="+id)
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("dispatch check %q: %s", id, data)
		}
	}
}

func TestDeepSubprocessBoundary(t *testing.T) {
	for _, body := range []string{"runIsolatedSDK(t, root, home, fixture, model, drive)", "runLocalScenario(t, sample)", "exec.CommandContext(ctx, exe)", "bin,err:=os.Executable()"} {
		if !needsOwnBinary([]byte(body)) {
			t.Fatalf("must preserve isolation for %s", body)
		}
	}
	if needsOwnBinary([]byte("testValue(t)")) {
		t.Fatal("ordinary in-process assertion")
	}
}
