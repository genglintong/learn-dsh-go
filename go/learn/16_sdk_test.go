package learn

import (
	"context"
	"io"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func Test16SDK(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "dsh")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, "../cmd/dsh")
	if err := build.Run(); err != nil {
		t.Fatalf("先在 go 目录验证 go build ./cmd/dsh：%v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "--profile", "sdk-minimal")
	cmd.Dir = root
	cmd.Env = []string{"DSH_STORE=" + root, "DSH_PROFILE=default", "HOME=" + root}
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	proof, err := Drive(Connect(out, in), root)
	in.Close()
	if err != nil {
		cancel()
	}
	exit := cmd.Wait()
	if err != nil || exit != nil {
		t.Fatalf("SDK 通信错误 %v，退出 %v", err, exit)
	}
	if !proof.Accepted || !proof.Matched || !proof.Completed || !slices.Contains(proof.Events, "tool/result") {
		t.Fatalf("必须关联收据、用户输入、工具结果与回合终点：%+v", proof)
	}
	t.Log("同一份输入已被接收、执行并结束")
}

// A synthetic peer lets us force both delivery orders. The process test above
// checks the real wire shape but does not promise either scheduling order.
func Test16ReceiptRaces(t *testing.T) {
	const initialized = `{"jsonrpc":"2.0","id":1,"result":{}}`
	const receipt = `{"jsonrpc":"2.0","id":2,"result":{"messageId":"m"}}`
	const user = `{"jsonrpc":"2.0","method":"session.event","params":{"sessionId":"demo","event":{"type":"user/message","data":{"id":"m","source":{"kind":"user"}}}}}`
	const contextUpdate = `{"jsonrpc":"2.0","method":"session.event","params":{"sessionId":"demo","event":{"type":"user/message","data":{"id":"extra","source":{"kind":"runtime-context"}}}}}`
	const end = `{"jsonrpc":"2.0","method":"session.event","params":{"sessionId":"demo","event":{"type":"turn/end","data":{"reason":{"kind":"completed"}}}}}`
	const idle = `{"jsonrpc":"2.0","id":3,"result":{}}`
	const shutdown = `{"jsonrpc":"2.0","id":4,"result":{}}`
	for _, tc := range []struct {
		a, b, e            string
		matched, completed bool
	}{
		{user, receipt, end, true, true},
		{receipt, user, end, true, true},
		{receipt, strings.Replace(user, "demo", "other", 1), end, false, true},
		{receipt, strings.Replace(user, `"m"`, `"other"`, 1), end, false, true},
		{receipt, user, strings.Replace(end, "completed", "aborted", 1), true, false},
	} {
		data := strings.Join([]string{initialized, tc.a, tc.b, contextUpdate, tc.e, idle, shutdown}, "\n") + "\n"
		proof, err := Drive(Connect(strings.NewReader(data), io.Discard), t.TempDir())
		if err != nil || !proof.Accepted || proof.Matched != tc.matched || proof.Completed != tc.completed {
			t.Fatalf("收据、来源与终止状态要分别判断，得到 %+v，错误 %v", proof, err)
		}
	}
}
