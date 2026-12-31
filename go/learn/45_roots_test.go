package learn

import (
	"errors"
	"slices"
	"testing"
)

func Test45NearestMarker(t *testing.T) {
	var seen []string
	dirs, err := InstructionDirs("/repo/ui/src", func(path string) (bool, error) {
		seen = append(seen, path)
		return path == "/repo/ui/.git" || path == "/repo/.git", nil
	})
	if err != nil || !slices.Equal(seen, []string{"/repo/ui/src/.git", "/repo/ui/.git"}) ||
		!slices.Equal(dirs, []string{"/repo/ui", "/repo/ui/src"}) {
		t.Fatalf("向上查 %q，向下读 %q，错误 %v", seen, dirs, err)
	}
	t.Log("检查", seen, "采用", dirs)
}

func Test45StopOrFail(t *testing.T) {
	dirs, err := InstructionDirs("/repo/ui", func(string) (bool, error) { return false, nil })
	if err != nil || !slices.Equal(dirs, []string{"/repo/ui"}) {
		t.Fatalf("没有标记时采用 %q", dirs)
	}
	denied := errors.New("marker unavailable")
	dirs, err = InstructionDirs("/repo/ui", func(string) (bool, error) { return false, denied })
	if !errors.Is(err, denied) || len(dirs) != 0 {
		t.Fatalf("不能把标记错误当作不存在，得到 %v %v", dirs, err)
	}
}
