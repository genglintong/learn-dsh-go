package learn

import (
	"slices"
	"testing"
)

func Test419ReadyLayers(t *testing.T) {
	list := []PackageUnit{{"stock", []string{"one"}}, {"sale", []string{"two", "broken", "unused"}}, {"last", []string{"three"}}}
	files := map[string]string{"one": "read", "two": "write", "three": "edit", "unused": "apply_patch"}
	var visited []string
	read := func(path string) (string, bool) {
		visited = append(visited, path)
		value, ok := files[path]
		return value, ok
	}
	active, skipped := ReadyLayers(list, read)
	if !slices.Equal(active, []string{"read", "edit"}) || !slices.Equal(skipped, []string{"sale"}) {
		t.Fatalf("应保留 read、edit，跳过整个 sale。实际生效 %v，跳过 %v", active, skipped)
	}
	if !slices.Equal(visited, []string{"one", "two", "broken", "three"}) {
		t.Fatalf("遇到坏文件只应停止当前包，访问顺序 %v", visited)
	}
	files["broken"] = "read_image"
	active, skipped = ReadyLayers(list, read)
	if len(skipped) != 0 || !slices.Equal(active, []string{"read", "write", "read_image", "apply_patch", "edit"}) {
		t.Fatal("修好后应按原声明顺序一次性带回整层")
	}
}
