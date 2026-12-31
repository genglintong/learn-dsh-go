package spill

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestDeep63UniquePublish(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	owner := "local"
	if Segment("图/😀~") != "~56FE~002F~D83D~DE00~007E" {
		t.Fatal("文件名需要按 UTF-16 单元转义")
	}
	s := &Store{Config: Config{Enabled: true, Root: filepath.Join(dir, "archive")}}
	var wg sync.WaitGroup
	const n = 12
	refs := make([]Ref, n)
	for i := range refs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			text := fmt.Sprintf("单价 %d", i)
			ref, err := s.Save(owner, "grep/图.txt", text)
			if err != nil {
				t.Errorf("保存失败 %v", err)
				return
			}
			refs[i] = ref
			if ref.Bytes != len(text) {
				t.Error("字节数错误")
			}
			b, err := os.ReadFile(ref.Locator)
			if err != nil || string(b) != text {
				t.Error("同名结果发生覆盖")
			}
		}()
	}
	wg.Wait()
	used := map[string]bool{}
	for _, ref := range refs {
		if ref.Locator == "" {
			t.Fatal("缺失回执")
		}
		if used[ref.Locator] || !strings.HasSuffix(ref.Locator, "-grep~002F~56FE.txt") {
			t.Error("冲突或命名错误")
		}
		used[ref.Locator] = true
		if s.ReadDir(owner, ref.Locator) != filepath.Join(s.Config.Root, Bucket(owner)) || s.ReadDir("other", ref.Locator) != "" {
			t.Error("会话边界丢失")
		}
	}
	t.Logf("相同建议名，并发 %d 份结果，独立文件 %d 份", n, len(used))
	root, err := os.OpenRoot(filepath.Dir(refs[0].Locator))
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	_, err = writeOnce(root, filepath.Dir(refs[0].Locator), filepath.Base(refs[0].Locator), "collision")
	if err == nil {
		t.Fatal("已存在的文件必须拒绝覆盖")
	}
}
