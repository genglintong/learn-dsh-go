package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"dsh-lesson/internal/exercise"
)

func TestNoOverwrite(t *testing.T) {
	root := t.TempDir()
	src := "../../learn"
	if err := exercise.Start(src, root, 1); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "01_ask.go")
	if err := os.WriteFile(file, []byte("my work"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{1, 2} {
		if err := exercise.Start(src, root, i); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(file); string(got) != "my work" {
			t.Fatal("overwrote an earlier attempt")
		}
	}
}

// Generate in reading order, as a learner repeatedly using one _work would.
// Starting chapter N in its own empty directory for every N would create
// N*(N+1) files. The full jump from an empty directory is tested separately.
func TestStarters(t *testing.T) {
	src, err := filepath.Abs("../../learn")
	if err != nil {
		t.Fatal(err)
	}
	independent := buildIndependent(t, src)
	// The reader keeps every earlier attempt. Once generation is complete,
	// overlay one starter at a time on the reference solutions for execution.
	dir := t.TempDir()
	slots := make(chan struct{}, 3)
	for i, ex := range exercise.Chapters {
		id := fmt.Sprintf("%02d", i+1)
		if err := exercise.Start(src, dir, i+1); err != nil {
			t.Fatalf("generate chapter %s: %v", id, err)
		}
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			slots <- struct{}{}
			defer func() { <-slots }()
			name := id + "_" + ex.Name + ".go"
			code, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil || !bytes.Contains(code, []byte("// TODO ")) {
				t.Fatalf("missing exercise %s", name)
			}
			source, err := os.ReadFile(filepath.Join(src, name))
			if err != nil {
				t.Fatal(err)
			}
			want, err := ex.Starter(source)
			if err != nil || !bytes.Equal(code, want) {
				t.Fatalf("later chapters changed the starter %s: %v", name, err)
			}
			if testing.Short() || independent.check(t, id, code, src, filepath.Join(dir, id+"_"+ex.Name+"_test.go")) {
				return
			}
			overlay := filepath.Join(t.TempDir(), "overlay.json")
			config, err := json.Marshal(map[string]any{"Replace": map[string]string{filepath.Join(src, name): filepath.Join(dir, name)}})
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(overlay, config, 0600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(t.Context(), "go", "test", "-overlay", overlay, "-run", "^Test"+id+"([^0-9]|$)", ".")
			cmd.Dir = src
			result, err := cmd.CombinedOutput()
			if err == nil || !bytes.Contains(result, []byte("--- FAIL: Test"+id)) || bytes.Contains(result, []byte("panic:")) {
				t.Fatalf("starter must compile and fail its own assertion: %s", result)
			}
		})
	}
}

func TestJumpSeedsExactlyTheMissingPrerequisites(t *testing.T) {
	dir := t.TempDir()
	src := "../../learn"
	last := len(exercise.Chapters)
	if err := exercise.Start(src, dir, last); err != nil {
		t.Fatal(err)
	}
	for i, ex := range exercise.Chapters {
		for _, suffix := range []string{".go", "_test.go"} {
			file := fmt.Sprintf("%02d_%s%s", i+1, ex.Name, suffix)
			want, err := os.ReadFile(filepath.Join(src, file))
			if err != nil {
				t.Fatal(err)
			}
			if i+1 == last && suffix == ".go" {
				want, err = ex.Starter(want)
				if err != nil {
					t.Fatal(err)
				}
			}
			got, err := os.ReadFile(filepath.Join(dir, file))
			if err != nil || !bytes.Equal(got, want) {
				t.Fatalf("jumped to %d with an incorrect %s: %v", last, file, err)
			}
		}
	}
}

func TestExamplesUseStudentCode(t *testing.T) {
	dir := t.TempDir()
	if err := exercise.Start("../../learn", dir, len(exercise.Chapters)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"shop", "quote", "repair", "team"} {
		file := filepath.Join(dir, "cmd", name, "main.go")
		data, err := os.ReadFile(file)
		if err != nil || !bytes.Contains(data, []byte(`"dsh-lesson/`+filepath.Base(dir)+`"`)) || bytes.Contains(data, []byte(`"dsh-lesson/learn"`)) {
			t.Fatalf("%s must link against reader's exercise directory", name)
		}
		if err := os.WriteFile(file, []byte("custom main"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := exercise.Start("../../learn", dir, len(exercise.Chapters)); err != nil {
			t.Fatal(err)
		}
		if got, _ := os.ReadFile(file); string(got) != "custom main" {
			t.Fatal("overwrote customized example")
		}
	}
}

func TestCartStart(t *testing.T) {
	dir := t.TempDir()
	src := "../../learn/cart"
	if err := exercise.StartCart(src, dir); err != nil {
		t.Fatal(err)
	}
	names, err := os.ReadDir(dir)
	if err != nil || len(names) != 3 || names[0].Name() != "gateway_test.go" || names[1].Name() != "quote.go" || names[2].Name() != "quote_test.go" {
		t.Fatal("项目只应提供入口、业务测试和网关测试")
	}
	code := filepath.Join(dir, "quote.go")
	starter, err := os.ReadFile(code)
	if err != nil || !bytes.Contains(starter, []byte("// TODO ")) || bytes.Contains(starter, []byte("ledger")) {
		t.Fatal("答案不应进入起点")
	}
	if !testing.Short() {
		cmd := exec.CommandContext(t.Context(), "go", "test", "-count=1", code, filepath.Join(dir, "quote_test.go"), filepath.Join(dir, "gateway_test.go"))
		result, err := cmd.CombinedOutput()
		if err == nil || bytes.Contains(result, []byte("panic:")) || bytes.Count(result, []byte("--- FAIL: TestCart")) != 6 || !bytes.Contains(result, []byte("--- FAIL: TestGateway")) {
			t.Fatalf("空白实现必须能编译并在六组业务验收与网关检查中分别失败：%s", result)
		}
	}
	for _, file := range names {
		if err := os.WriteFile(filepath.Join(dir, file.Name()), []byte("my work"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := exercise.StartCart(src, dir); err != nil {
		t.Fatal(err)
	}
	for _, file := range names {
		if data, _ := os.ReadFile(filepath.Join(dir, file.Name())); string(data) != "my work" {
			t.Fatal("重新生成覆盖了已有文件")
		}
	}
}
