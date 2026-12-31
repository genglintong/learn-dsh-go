// Command clinic puts the real SDK file tools in a two-tool Go harness.
// No shell, source checkout, arbitrary path or arbitrary compilation.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dsh-lesson/harness"
	"dsh-lesson/internal/project"
	"dsh-lesson/learn"
)

const (
	price  = "price.go"
	broken = "package price\n\nfunc Total(q int) int { return q + 7 }\n"
	fixed  = "package price\n\nfunc Total(q int) int { return q * 7 }\n"
	review = "// reviewed\n"
)

var errMissingProof = errors.New("incomplete repair evidence")

func main() {
	live := flag.Bool("live", false, "用显式配置的 Chat Completions 服务替换脚本模型")
	patch := flag.Bool("patch", false, "用 apply_patch 代替 edit")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	action := "edit"
	if *patch {
		action = "apply_patch"
	}
	var model harness.Model = fixture{action: action}
	if *live {
		provider, err := harness.NewChatCompletions(os.Getenv("DSH_BASE_URL"), os.Getenv("DSH_MODEL"), os.Getenv("DEEPSEEK_API_KEY"))
		if err != nil {
			fmt.Fprintln(os.Stderr, "-live 需要通过环境配置 DSH_BASE_URL、DSH_MODEL、DEEPSEEK_API_KEY")
			os.Exit(2)
		}
		model = provider
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	err := clinic(ctx, model, action, os.Stdout)
	if err != nil {
		var code harness.Code
		switch {
		case errors.Is(err, errMissingProof):
			fmt.Fprintln(os.Stderr, "未通过验收。需要先发现冲突，再重读、保留批注、修正表达式并读回。")
		case errors.As(err, &code):
			fmt.Fprintln(os.Stderr, "运行中断，代码", code)
		default:
			fmt.Fprintln(os.Stderr, "练习没有完成。检查本地测试环境和模型配置。")
		}
		os.Exit(1)
	}
}

type fixture struct{ action string }

func (f fixture) Complete(_ context.Context, in []harness.Message, _ []harness.ToolDefinition) (harness.Message, error) {
	round := 0
	for _, m := range in {
		if m.Role == "tool" {
			round++
		}
	}
	if round >= 5 {
		return harness.Message{Role: "assistant", Content: "done"}, nil
	}
	name := "read"
	args := map[string]string{"file_path": price}
	if round == 1 || round == 3 {
		name = f.action
		if name == "edit" {
			args["old_string"], args["new_string"] = "q + 7", "q * 7"
		} else {
			args = map[string]string{"input": "*** Begin Patch\n*** Update File: price.go\n@@\n-func Total(q int) int { return q + 7 }\n+func Total(q int) int { return q * 7 }\n*** End Patch"}
		}
	}
	data, _ := json.Marshal(args)
	call := harness.ToolCall{ID: fmt.Sprintf("step-%d", round+1), Type: "function", Function: harness.ToolFunction{Name: name, Arguments: string(data)}}
	return harness.Message{Role: "assistant", ToolCalls: []harness.ToolCall{call}}, nil
}

// Reuse the parser instead of a string prefix: a valid first operation
// could otherwise hide a second, unauthorized destination.
func allowed(name string, args map[string]any) bool {
	if name == "apply_patch" {
		input, _ := args["input"].(string)
		return project.UpdatesOnly(input, price)
	}
	return (name == "read" || name == "edit") && args["file_path"] == price
}

func clinic(ctx context.Context, model harness.Model, action string, log io.Writer) error {
	if ok, err := learn.CheckPrice(ctx, broken); err != nil {
		return err
	} else if ok {
		return errMissingProof
	}
	fmt.Fprintln(log, "起点 · 独立测试已复现错误，Total(3) = 10")
	cwd, err := os.MkdirTemp("", "dsh-clinic-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(cwd)
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return err
	}
	path := filepath.Join(cwd, price)
	if err = os.WriteFile(path, []byte(broken), 0600); err != nil {
		return err
	}
	config := project.Defaults()
	config.ReadImage, config.Write, config.Edit, config.ApplyPatch = false, false, action == "edit", action == "apply_patch"
	session := project.Session{Store: &project.Store{}, Observed: &project.Observations{}, Config: config, Current: func() project.Access { return project.Access{CWD: cwd} }}
	tools := session.Tools()
	for i := range tools {
		run := tools[i].RunContent
		tools[i].RunContent = func(ctx context.Context, args map[string]any) harness.ToolOutput {
			out := run(ctx, args)
			out.Text = strings.ReplaceAll(out.Text, path, price)
			return out
		}
	}
	registry, err := harness.NewSDKRegistry("", tools...)
	if err != nil {
		return err
	}
	app := harness.App{Registry: registry, Model: model, Rounds: 9, MaxParallelToolCalls: 1}
	turn := harness.SDKTurn{BeforeTool: func(_ context.Context, call harness.ToolCall, args map[string]any) (*harness.ToolOutput, error) {
		if allowed(call.Function.Name, args) {
			return nil, nil
		}
		return &harness.ToolOutput{Code: "tool_denied", Text: "Error: only price.go is allowed. Use that exact relative path and update the existing file."}, nil
	}}
	phase := 0
	turn.Observe = func(e harness.Event, _ int) error {
		switch e.Type {
		case "model.request":
			fmt.Fprintf(log, "第 %d 轮\n", e.Round)
		case "tool.result":
			name := e.Tool
			if name != "read" && name != action {
				name = "其他工具"
			}
			fmt.Fprintf(log, "  %s", name)
			if e.Code != "" {
				fmt.Fprintf(log, " · %s", e.Code)
			}
			fmt.Fprintln(log)
			switch {
			case phase == 0 && name == "read" && e.Code == "" && strings.Contains(e.Text, "q + 7"):
				if err := os.WriteFile(path, []byte(review+broken), 0600); err != nil {
					return err
				}
				fmt.Fprintln(log, "  另一位编辑者刚保存批注")
				phase++
			case phase == 1 && name == action && e.Code == "FS_STALE_VERSION":
				phase++
			case phase == 2 && name == "read" && e.Code == "" && strings.Contains(e.Text, "// reviewed") && strings.Contains(e.Text, "q + 7"):
				phase++
			case phase == 3 && name == action && e.Code == "":
				phase++
			case phase == 4 && name == "read" && e.Code == "" && strings.Contains(e.Text, "// reviewed") && strings.Contains(e.Text, "q * 7"):
				phase++
			}
		}
		return nil
	}
	prompt := "Use only the exact relative path price.go and issue one tool call per turn. Read the whole file, then use " + action + " to change only q + 7 to q * 7. Preserve all other content and whitespace exactly, including comments. On a stale file conflict read the full file again before retrying the update. After success read the whole file again to verify, then finish. No other files."
	if _, err = app.RunSDKObserved(ctx, prompt, "exercise", turn); err != nil {
		return err
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if phase != 5 || string(raw) != review+fixed {
		return errMissingProof
	}
	// Execute only the independently allowlisted fixture, outside the model's directory.
	ok, err := learn.CheckPrice(ctx, strings.TrimPrefix(string(raw), review))
	if err != nil {
		return err
	}
	if !ok {
		return errMissingProof
	}
	fmt.Fprintln(log, "通过 · 已保留批注，独立测试覆盖数量 1、3、100，Total(3) = 21")
	return nil
}
