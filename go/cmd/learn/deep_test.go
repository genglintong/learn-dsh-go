package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"dsh-lesson/internal/exercise"
)

func TestDeepOverlay(t *testing.T) {
	slots := make(chan struct{}, 3)
	builds := deepBuilds(t)
	for i := 1; i <= len(exercise.Chapters); i++ {
		ex, ok := exercise.Deep[i]
		if !ok {
			continue
		}
		id := fmt.Sprintf("%02d", i)
		t.Run(id, func(t *testing.T) {
			t.Parallel()
			slots <- struct{}{}
			defer func() { <-slots }()
			dir := t.TempDir()
			pkg := exercise.DeepPackage(i)
			src, err := filepath.Abs("../../" + pkg)
			if err != nil {
				t.Fatal(err)
			}
			if err := exercise.StartDeep(src, dir, i); err != nil {
				t.Fatal(err)
			}
			name := filepath.Join(dir, ex.Name+".go")
			starter, err := os.ReadFile(name)
			if err != nil || !bytes.Contains(starter, []byte("// TODO ")) {
				t.Fatalf("bad starter for %s", name)
			}
			if !testing.Short() {
				cmd := starterCheck(t, builds[pkg], id, pkg, src, dir, starter)
				output, err := cmd.CombinedOutput()
				if err == nil || !bytes.Contains(output, []byte("--- FAIL: TestDeep"+id)) || bytes.Contains(output, []byte("panic:")) {
					t.Fatalf("must compile and fail a real assertion: %s", output)
				}
			}
			if err := os.WriteFile(name, []byte("learner version"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := exercise.StartDeep(src, dir, i); err != nil {
				t.Fatal(err)
			}
			if got, _ := os.ReadFile(name); string(got) != "learner version" {
				t.Error("overwrote learner code")
			}
		})
	}
}
