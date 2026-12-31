package profile

import (
	"os"
	"testing"
)

func TestDeep266Commit(t *testing.T) {
	o := setup(t)
	first := start(t, o)
	second := start(t, o)
	require(t, first.Edit(t.Context(), "shelf", set(Row{"label": "other"})))
	require(t, second.Edit(t.Context(), "shelf", func(current, inherited Row) (Row, error) {
		if current["label"] != "other" || inherited["label"] != "base" {
			return nil, ErrConflict
		}
		return Row{"label": "latest"}, nil
	}))
	if entry(second, "shelf").Override["label"] != "latest" {
		t.Fatal("未从锁内的最新值开始修改")
	}
	const external = "# external\n[]\n"
	err := second.Edit(t.Context(), "shelf", func(Row, Row) (Row, error) {
		return Row{"label": "stale"}, os.WriteFile(second.Path(), []byte(external), 0600)
	})
	if err != ErrConflict || readDoc(t, second) != external {
		t.Fatal("不得覆盖编辑过程中外部写入的版本")
	}
}
