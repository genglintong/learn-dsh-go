// Command shop wires the first five exercises into an executable.
// This scripted model intentionally requests both tools under either policy.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"

	"dsh-lesson/learn"
)

func main() {
	restricted := flag.Bool("status-only", false, "只允许查询目录状态")
	flag.Parse()
	quantity, err := strconv.Atoi(flag.Arg(0))
	if flag.NArg() != 1 || err != nil {
		fmt.Fprintln(os.Stderr, "请输入一个整数，例如 3。可在数字前加 -status-only")
		os.Exit(2)
	}
	policy := learn.Permit("catalog_status", "catalog_total")
	if *restricted {
		policy = learn.Permit("catalog_status")
	}
	fmt.Println("当前清单", policy.Visible())
	out, err := learn.Loop(context.Background(), learn.ModelFunc(report), policy.Guard(learn.Catalog), nil, "report "+strconv.Itoa(quantity), 2)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for i, m := range out {
		fmt.Printf("%d  %-10s %s", i+1, m.Role, m.ReplyTo)
		for _, c := range m.Calls {
			fmt.Printf(" %s→%s", c.ID, c.Name)
		}
		fmt.Println(" " + m.Text)
	}
}

func report(_ context.Context, messages []learn.Message) (learn.Message, error) {
	reply := learn.Message{Role: "assistant"}
	if len(messages) == 1 {
		qty, err := strconv.Atoi(strings.TrimPrefix(messages[0].Text, "report "))
		if err != nil {
			return reply, err
		}
		args, err := json.Marshal(map[string]int{"quantity": qty})
		if err != nil {
			return reply, err
		}
		reply.Calls = []learn.Call{
			{ID: "call-1", Name: "catalog_status", Args: json.RawMessage(`{}`)},
			{ID: "call-2", Name: "catalog_total", Args: args},
		}
		return reply, nil
	}
	if len(messages) != 4 || messages[2].ReplyTo != "call-1" || messages[3].ReplyTo != "call-2" {
		return reply, errors.New("第二次请求必须带上两条匹配的工具结果")
	}
	reply.Text = messages[2].Text + " | " + messages[3].Text
	return reply, nil
}
