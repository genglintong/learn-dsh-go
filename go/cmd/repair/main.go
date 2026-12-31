// Command repair is a self-contained coding exercise. It never writes a user project.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"time"

	"dsh-lesson/harness"
	"dsh-lesson/learn"
)

func main() {
	live := flag.Bool("live", false, "use the explicitly configured Chat Completions endpoint")
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	var model harness.Model = harness.Scripted{}
	prompt := "fix total"
	if *live {
		base := os.Getenv("DSH_BASE_URL")
		provider, err := harness.NewChatCompletions(base, os.Getenv("DSH_MODEL"), os.Getenv("DEEPSEEK_API_KEY"))
		if base == "" || err != nil {
			fmt.Fprintln(os.Stderr, "-live 需要配置 DSH_BASE_URL、DSH_MODEL 和 DEEPSEEK_API_KEY")
			os.Exit(2)
		}
		model = provider
		prompt = "Read price.go. Total(q) should multiply q by 7. Replace only the incorrect expression using edit, preserving formatting. Read the result again and finish."
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	fmt.Println("练习项目 price.go · 单价 7 · 先用 go test 复现错误")
	err := learn.Repair(ctx, model, prompt, func(e harness.Event) error {
		switch e.Type {
		case "turn.started":
			fmt.Println("初始测试失败，开始修复")
		case "model.request":
			fmt.Printf("第 %d 次请求模型\n", e.Round)
		case "tool.result":
			if e.Code != "" {
				fmt.Printf("  工具返回 %s\n", e.Code)
			} else {
				switch e.Tool {
				case "read", "edit":
					fmt.Println("  " + e.Tool + " price.go")
				}
			}
		case "turn.completed":
			fmt.Println("模型已结束，重新运行 go test")
		}
		return nil
	})
	if err != nil {
		switch err {
		case harness.Code("provider_http"):
			fmt.Fprintln(os.Stderr, "模型服务返回了 HTTP 错误。请检查地址、权限及模型支持的请求格式。")
		case harness.Code("provider_transport"):
			fmt.Fprintln(os.Stderr, "模型连接中断或请求超时。")
		case harness.Code("provider_stream"), harness.Code("invalid_model_response"):
			fmt.Fprintln(os.Stderr, "模型流或工具调用不完整。请检查服务的 Chat Completions 兼容性。")
		case harness.Code("round_limit"):
			fmt.Fprintln(os.Stderr, "达到轮次上限，未完成修复。")
		case learn.ErrUnverified:
			fmt.Fprintln(os.Stderr, "模型已结束，但重新运行的 Go 测试仍然失败。")
		default:
			fmt.Fprintln(os.Stderr, "修复未通过。检查修改范围和 Go 测试环境。")
		}
		os.Exit(1)
	}
	fmt.Println("PASS · Total(1)=7 · Total(3)=21 · Total(100)=700")
}
