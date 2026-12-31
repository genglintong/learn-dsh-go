package plugin

import (
	"testing"
)

func TestDeep348RestoreOld(t *testing.T) {
	q := packageLesson(t, true)
	r := q.manager.UpdateBundle(t.Context(), "extra", "2.0.0", UpdateOptions{RequestID: "upgrade"})
	same(t, r.From, "1.0.0")
	same(t, r.Step, "install")
	same(t, r.Result.Stage, "enable")
	same(t, r.Result.Application, "failed")
	if r.Restore == nil {
		t.Fatal("缺少恢复结果")
	}
	same(t, r.Restore.Application, "applied")
	same(t, q.installed("extra"), "1.0.0")
	same(t, q.selected("extra"), true)
}
