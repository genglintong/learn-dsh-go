package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestDeep450Present(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "price"), []byte("12"), 0600); err != nil {
		t.Fatal(err)
	}
	row := map[string]any{"path": "price", "description": "price"}
	for _, other := range []string{"missing", "."} {
		bad := collectPresentation(t.Context(), root, []any{row, map[string]any{"path": other}})
		if bad.Code == "" || bad.Meta != nil {
			t.Fatal("不完整的批次不应生成交付元数据")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if stopped := collectPresentation(ctx, root, []any{row}); stopped.Code != "ABORTED" || stopped.Meta != nil {
		t.Fatal("已取消的调用不能发布")
	}
	ok := collectPresentation(t.Context(), root, []any{row})
	files, valid := ok.Meta["presented"].([]map[string]any)
	path, err := filepath.EvalSymlinks(filepath.Join(root, "price"))
	if err != nil {
		t.Fatal(err)
	}
	if ok.Code != "" || !valid || len(files) != 1 || files[0]["path"] != path || files[0]["description"] != "price" {
		t.Fatal("待交付的真实文件和描述不符")
	}
}
