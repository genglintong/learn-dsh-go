package storage

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// The supervisor owns the temporary root. Each writer closes before another
// process opens the same files. No production runtime calls another port.
func TestStorageExchange(t *testing.T) {
	root := os.Getenv("DSH_TEST_STORAGE_ROOT")
	if root == "" {
		t.Skip("set DSH_TEST_STORAGE_ROOT to the fixed original component installation")
	}
	node := os.Getenv("DSH_TEST_STORAGE_NODE")
	if node == "" {
		node = "node"
	}
	tests, e := filepath.Abs("../../../tests")
	must(t, e)
	ports := []string{"Go", "Original", "TypeScript"}
	for _, pair := range [][2]string{{Single, Single}, {Single, PerRecord}, {PerRecord, PerRecord}} {
		for _, writer := range ports {
			for _, reader := range ports {
				t.Run(pair[0]+"-"+pair[1]+"/"+writer+"-"+reader, func(t *testing.T) {
					dir := t.TempDir()
					for i, port := range []string{writer, reader} {
						stage := []string{"seed", "resume"}[i]
						if port == "Go" {
							exchangeGo(t, dir, stage, pair[i], pair[0])
							continue
						}
						script := "storage-original.mjs"
						if port == "TypeScript" {
							script = "storage-exchange.mjs"
						}
						ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
						cmd := exec.CommandContext(ctx, node, filepath.Join(tests, script), "exchange/"+stage+"/"+pair[i]+"/"+pair[0])
						cmd.Dir = dir
						cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "DSH_HOME=" + dir, "DSH_TEST_STORAGE_ROOT=" + root}
						err := cmd.Run()
						cancel()
						if err != nil {
							t.Fatalf("%s %s failed: %v", port, stage, err)
						}
					}
					store := NewJSON(dir, nil)
					defer store.Close()
					spec := basket()
					spec.Layout = pair[1]
					d := opened(t, store, spec)
					g, e := d.Global()
					must(t, e)
					if string(g) != "4" || read(t, d, "A") != "14" || read(t, d, "B") != "" {
						t.Fatal("restart lost state")
					}
					if pair[1] == PerRecord {
						document(t, filepath.Join(dir, "basket", prices, "A.json"), `{"version":2,"record":14}`)
					} else {
						document(t, filepath.Join(dir, "basket.json"), `{"unit":{"name":"basket","version":2},"global":4,"tables":{"prices":{"A":14}}}`)
					}
				})
			}
		}
	}
}

func exchangeGo(t *testing.T, dir, stage, layout, prior string) {
	t.Helper()
	store := NewJSON(dir, nil)
	defer store.Close()
	spec := basket()
	spec.Layout = layout
	if stage == "seed" {
		spec.Version = 1
		spec.CompatibleVersions = nil
	}
	d := opened(t, store, spec)
	if stage == "seed" {
		must(t, d.Put(prices, "A", Value("7")))
		must(t, d.Put(prices, "B", Value("8")))
		must(t, d.SetGlobal(Value("3")))
		return
	}
	g, e := d.Global()
	must(t, e)
	want := "3"
	if layout != prior {
		want = "1"
	}
	if string(g) != want || read(t, d, "A") != "7" || read(t, d, "B") != "8" {
		t.Fatal("resume input")
	}
	_, e = d.Update(prices, "A", func(Value) (Value, error) { return Value("14"), nil })
	must(t, e)
	if n, err := d.DeleteMany(prices, []string{"B", "B"}); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	must(t, d.SetGlobal(Value("4")))
}
