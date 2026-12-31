package exercise

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Only edit an isolated copy of ONE reference file per trial. A mutation
// must still compile. A failed build, skipped test, or panic earns no credit.
type mutation struct{ old, replacement, hint string }

var proofs = map[int][]mutation{
	4: {
		{"if round == limit {", "if round > limit {", "预算用尽时，谁数过工具真正执行了几次？"},
		{" || seen[c.ID] {", " {", "第二个请求也用第一个 ID，会发生什么？"},
		{"ReplyTo: c.ID", "ReplyTo: reply.Calls[0].ID", "第二个结果带着哪一个 ID 进入下一次模型请求？"},
	},
	7: {
		{"\n\treturn Message{}, ErrStream\n}", "\n\treturn Message{Role: \"assistant\", Text: text.String()}, nil\n}", "收到了内容却没有终止帧，能交给上层吗？"},
		{`choice.Finish != "tool_calls"`, `choice.Finish != "tool_calls" && choice.Finish != "length"`, "模型报告内容截断，后面的 [DONE] 能补救吗？"},
		{"slices.Sort(order)", "order = slices.Clone(order)", "编号 1 先于编号 0 到达时，交付顺序由谁决定？"},
	},
	20: {
		{"!waiting[s.SenderSessionID]", "false", "把两条来自 B 的通知发给正在等 A、B 的父任务。"},
		{"return io.ErrUnexpectedEOF", "return io.EOF", "任务都完成与通道提前关闭，调用者能区分吗？"},
		{"if err := handle(notice); err != nil {\n\t\t\t\treturn err\n\t\t\t}", "_ = handle(notice)", "回调拒绝交付时，谁会收到它的错误？"},
	},
}

func ProofCount(index int) int { return len(proofs[index]) }

type testEvent struct {
	Action, Test, Output string
}

func verdict(events io.Reader, name string, exit error) (bool, error) {
	dec := json.NewDecoder(events)
	var test, pack string
	var abnormal bool
	for {
		var event testEvent
		err := dec.Decode(&event)
		if err == io.EOF {
			break
		}
		if err != nil {
			return false, err
		}
		switch event.Action {
		case "skip", "pass", "fail":
			if event.Test == name {
				test = event.Action
			}
			if event.Test == "" {
				pack = event.Action
			}
		case "output":
			line := strings.TrimSpace(event.Output)
			if strings.HasPrefix(line, "panic:") || strings.HasPrefix(line, "fatal error:") || strings.HasPrefix(line, "runtime:") {
				abnormal = true
			}
		}
	}
	if abnormal {
		return false, errors.New("测试异常退出，不能把 panic 或卡死算作发现错误")
	}
	if test == "pass" && pack == "pass" && exit == nil {
		return true, nil
	}
	var failure *exec.ExitError
	if test == "fail" && pack == "fail" && errors.As(exit, &failure) && failure.ExitCode() == 1 {
		return false, nil
	}
	return false, fmt.Errorf("没有取得 %s 的有效断言结果，请检查构建、测试名和跳过条件", name)
}

func tryProof(ctx context.Context, root, dir, fn, overlay string) (bool, error) {
	args := []string{"test", "-json", "-count=1", "-timeout=8s", "-run", "^" + fn + "$"}
	if overlay != "" {
		args = append(args, "-overlay="+overlay)
	}
	cmd := exec.CommandContext(ctx, "go", append(args, "./"+dir)...)
	cmd.Dir = root
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	return verdict(bytes.NewReader(out), fn, err)
}

// Prove checks a reader's test against the reference, then one fault at a
// time. It never invokes the student's _work or changes the package on disk.
func Prove(ctx context.Context, root string, index int, log io.Writer) (int, error) {
	changes := proofs[index]
	if len(changes) == 0 {
		return 0, errors.New("反向练习可选 04、07、20")
	}
	root, err := filepath.Abs(root)
	if err != nil {
		return 0, err
	}
	dir := fmt.Sprintf("_prove%02d", index)
	fn := fmt.Sprintf("TestProof%02d", index)
	start, err := os.ReadFile(filepath.Join(root, "internal", "exercise", "testdata", fmt.Sprintf("start%02d_test.go", index)))
	if err != nil {
		return 0, err
	}
	if err = ensureDir(filepath.Join(root, dir)); err != nil {
		return 0, err
	}
	if err = writeOnce(filepath.Join(root, dir, "proof_test.go"), start); err != nil {
		return 0, err
	}
	fmt.Fprintf(log, "编辑 %s/proof_test.go 的 %s\n先单独检查 go test -v ./%s\n", dir, fn, dir)
	return evaluate(ctx, root, dir, index, log)
}

func evaluate(ctx context.Context, root, dir string, index int, log io.Writer) (int, error) {
	fn := fmt.Sprintf("TestProof%02d", index)
	ref := filepath.Join(root, "learn", fmt.Sprintf("%02d_%s.go", index, Chapters[index-1].Name))
	data, err := os.ReadFile(ref)
	if err != nil {
		return 0, fmt.Errorf("请先进入仓库的 go 目录：%w", err)
	}

	changes := proofs[index]
	passed, err := tryProof(ctx, root, dir, fn, "")
	if err != nil {
		return 0, err
	}
	if !passed {
		return 0, errors.New("参考实现也被判错了，先用上面那条命令检查预期")
	}
	fmt.Fprintln(log, "参考实现通过")
	tmp, err := os.MkdirTemp("", "dsh-proof-")
	if err != nil {
		return 0, err
	}
	defer os.RemoveAll(tmp)
	var detected int
	for i, m := range changes {
		if bytes.Count(data, []byte(m.old)) != 1 {
			return 0, fmt.Errorf("练习 %02d 的第 %d 处代码已变化，请检查变更位置", index, i+1)
		}
		modified := bytes.Replace(data, []byte(m.old), []byte(m.replacement), 1)
		file := filepath.Join(tmp, fmt.Sprintf("trial%d.go", i))
		if err = os.WriteFile(file, modified, 0600); err != nil {
			return 0, err
		}
		config, err := json.Marshal(map[string]any{"Replace": map[string]string{ref: file}})
		if err != nil {
			return 0, err
		}
		overlay := filepath.Join(tmp, "overlay.json")
		if err = os.WriteFile(overlay, config, 0600); err != nil {
			return 0, err
		}
		passed, err = tryProof(ctx, root, dir, fn, overlay)
		if err != nil {
			return 0, err
		}
		if passed {
			fmt.Fprintf(log, "漏过 %d  %s\n", i+1, m.hint)
		} else {
			detected++
			fmt.Fprintf(log, "发现 %d\n", i+1)
		}
	}
	fmt.Fprintf(log, "发现 %d / %d 个故障\n", detected, len(changes))
	return detected, nil
}
