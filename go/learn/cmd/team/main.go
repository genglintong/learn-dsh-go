// Team splits a report into two read-only tasks. Only their closing
// messages are visible to the joining goroutine.
package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"sync"

	"dsh-lesson/harness"
	"dsh-lesson/learn"
)

func quote(ctx context.Context, quantity int) error {
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	defer func() { cancel(); workers.Wait() }()
	reg, err := harness.NewRegistry("")
	if err != nil {
		return err
	}
	tasks := []string{"status", "total " + strconv.Itoa(quantity)}
	inbox := make(chan harness.Settlement, len(tasks))
	var names harness.ChildNames
	var started []harness.Activation
	start := func(ctx context.Context, name, prompt string) error {
		workers.Go(func() {
			draft, err := harness.Run(ctx, harness.Scripted{}, reg, nil, prompt, 2)
			inbox <- harness.NewSettlement(name, draft.Text, err)
		})
		return nil
	}
	for _, task := range tasks {
		receipt, err := learn.StartChild(ctx, &names, nil, task, start)
		if err != nil {
			return err
		}
		started = append(started, receipt)
		fmt.Println("已启动", receipt.Name)
	}
	answers := map[string]string{}
	err = learn.Deliver(ctx, started, inbox, func(s harness.Settlement) error {
		if s.Source.StopReason != "completed" || len(s.Content) != 3 {
			return learn.ErrNotice
		}
		answers[s.Source.SenderSessionID] = s.Content[2].Text
		fmt.Println("已收到", s.Source.SenderSessionID)
		return nil
	})
	if err != nil {
		return err
	}
	status, total := answers["child-"+started[0].Name], answers["child-"+started[1].Name]
	if status != "catalog:ok" || total != "total:"+strconv.Itoa(quantity*7) {
		return learn.ErrNotice
	}
	fmt.Println(status + " | " + total)
	return nil
}

func main() {
	if len(os.Args) == 2 {
		if q, err := strconv.Atoi(os.Args[1]); err == nil && q >= 1 && q <= 100 {
			if err := quote(context.Background(), q); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
	}
	fmt.Fprintln(os.Stderr, "请给出 1 到 100 之间的整数")
	os.Exit(2)
}
