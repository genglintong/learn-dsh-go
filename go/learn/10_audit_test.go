package learn

import (
	"dsh-lesson/harness"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test10Audit(t *testing.T) {
	app, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	app.Audit = true
	if _, err = app.Run(t.Context(), "hello", ""); err != nil {
		t.Fatal(err)
	}
	if _, err = app.Run(t.Context(), "loop", ""); !errors.Is(err, harness.Code("round_limit")) {
		t.Fatal("期望 round_limit")
	}
	stopped := errors.New("simulated observer failure")
	_, err = app.RunObserved(t.Context(), "hello", "", func(e harness.Event) error {
		if e.Type == "turn.completed" {
			return stopped
		}
		return nil
	})
	if !errors.Is(err, stopped) {
		t.Fatal("没有触发提交前的中断")
	}
	view, err := Inspect(app, "demo")
	records, replayErr := app.Replay("demo")
	if err != nil || replayErr != nil || len(records) != 1 || view.Failed != 2 || view.Committed != 1 || view.Open != 0 {
		t.Fatalf("执行 3 次只应提交 1 次，得到 %+v，回放 %d 条，错误 %v/%v", view, len(records), err, replayErr)
	}
	t.Log("模型已经回答，观察者仍可让提交失败。3 次尝试 → 1 次提交，2 次失败")

	// Leave one valid audit line and half a line in the synthetic log.
	// Neither a terminal failure nor a published revision has been observed.
	path := filepath.Join(app.Journal.Root, ".attempts", "demo", strings.Repeat("0", 32)+".jsonl")
	data := []byte(`{"seq":1,"type":"turn.started"}
{"seq":2,"type":`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if view, err = Inspect(app, "demo"); err != nil || view != (Evidence{Committed: 1, Failed: 2, Open: 1}) {
		t.Fatalf("半行尾巴不能被判为成功或失败，得到 %+v，错误 %v", view, err)
	}
	t.Log("未写完的最后一行被忽略，新增 1 次未闭合尝试")
}
