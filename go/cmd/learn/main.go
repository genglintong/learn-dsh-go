// Command learn creates a student's next exercise from the tested Go reference.
// Run it in the go/ directory. Existing files are never overwritten.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"

	"dsh-lesson/internal/exercise"
)

func main() {
	deep := flag.Bool("deep", false, "在 _deepNN 替换真实运行时中的一个函数")
	solo := flag.Bool("solo", false, "在 _soloNN 单独练习，保留 _work 主线")
	prove := flag.Bool("prove", false, "给参考实现写反例，自动检查三处故障")
	flag.Parse()
	if *solo && *deep || *prove && (*solo || *deep) {
		fmt.Fprintln(os.Stderr, "-solo、-deep 和 -prove 一次只选一种")
		os.Exit(2)
	}
	if flag.NArg() == 1 && flag.Arg(0) == "demo" {
		if *deep || *prove || *solo {
			fmt.Fprintln(os.Stderr, "用 go run ./cmd/learn demo 单独生成示范")
			os.Exit(2)
		}
		if err := exercise.StartDemo("learn", "_demo"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("入门示范 · 前五章的完整代码在 _demo，已有文件保持原样。")
		fmt.Println("运行 go run ./_demo/cmd/shop 3")
		return
	}

	if flag.NArg() == 1 && flag.Arg(0) == "cart" {
		if *deep || *prove || *solo {
			fmt.Fprintln(os.Stderr, "独立实战单独运行 go run ./cmd/learn cart")
			os.Exit(2)
		}
		if err := exercise.StartCart("learn/cart", "_cart"); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Println("独立实战 · 双商品报价")
		fmt.Println("先看 ../book/cart.md，在 _cart/quote.go 写 Quote，可以自由增加文件。")
		fmt.Println("先跑 go test -v ./_cart -run '^TestCartInput$'，最后跑 go test -race ./_cart")
		return
	}
	if flag.NArg() == 0 {
		for i, ex := range exercise.Chapters {
			if *prove && exercise.ProofCount(i+1) == 0 {
				continue
			}
			if *deep {
				var ok bool
				ex, ok = exercise.Deep[i+1]
				if !ok {
					continue
				}
			}
			fmt.Printf("%02d  %-14s %s\n", i+1, ex.Function, ex.Goal)
		}
		if !*deep && !*prove && !*solo {
			fmt.Println("demo  shop           先用 Go 标准库看一笔报价，保留 _work 里的作答")
			fmt.Println("cart  Quote          独立实战，给两种商品做同一份报价")
		}
		return
	}
	index, err := strconv.Atoi(flag.Arg(0))
	if flag.NArg() != 1 || err != nil || index < 1 || index > len(exercise.Chapters) {
		fmt.Fprintf(os.Stderr, "在 go 目录使用 go run ./cmd/learn [-solo|-deep|-prove] 01 … %02d，也可以单独选 demo 或 cart\n", len(exercise.Chapters))
		os.Exit(2)
	}
	if *prove {
		detected, err := exercise.Prove(context.Background(), ".", index, os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if detected < exercise.ProofCount(index) {
			os.Exit(1)
		}
		return
	}
	if *deep {
		dst := fmt.Sprintf("_deep%02d", index)
		pkg := exercise.DeepPackage(index)
		if err := exercise.StartDeep(pkg, dst, index); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		ex := exercise.Deep[index]
		fmt.Printf("进阶 %02d · %s\n编辑 %s/%s.go 的 %s\n运行 go test -overlay=./%s/overlay.json -v ./%s -run '^TestDeep%02d([^0-9]|$)'\n", index, ex.Goal, dst, ex.Name, ex.Function, dst, pkg, index)
		return
	}
	dst := "_work"
	if *solo {
		dst = fmt.Sprintf("_solo%02d", index)
	} else if index > 1 {
		fmt.Printf("跳章会用参考实现补齐缺少的前置章节。单独练习可用 go run ./cmd/learn -solo %02d。\n", index)
	}
	if err := exercise.Start("learn", dst, index); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ex := exercise.Chapters[index-1]
	fmt.Printf("%02d · %s\n编辑 %s/%02d_%s.go 的 %s\n运行 go test -v ./%s -run '^Test%02d([^0-9]|$)'\n", index, ex.Goal, dst, index, ex.Name, ex.Function, dst, index)
}
