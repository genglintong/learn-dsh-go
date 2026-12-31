//go:build unix

package main

import (
	"syscall"
	"time"
)

type bashOwnedProcess struct {
	pid, parent, session int
	started              string
	stopped              bool
}

func (process bashOwnedProcess) matches(row bashOwnedProcess) bool {
	return process.started != "" && process.pid == row.pid && process.started == row.started
}

// Keep identities observed while the shell is still the verified owner. A
// previously observed child can outlive its parent or change process groups.
type bashProcessTree struct {
	root     bashOwnedProcess
	children map[int]bashOwnedProcess
}

func newBashProcessTree(pid int) bashProcessTree {
	root, _ := readBashProcess(pid)
	return bashProcessTree{root: root, children: make(map[int]bashOwnedProcess)}
}

func (tree *bashProcessTree) observe() error {
	rows, err := snapshotBashProcesses()
	if err != nil {
		return err
	}
	for pid, child := range tree.children {
		if row := rows[pid]; !child.matches(row) || row.stopped {
			delete(tree.children, pid)
		}
	}
	if root := rows[tree.root.pid]; !tree.root.matches(root) || root.stopped {
		return nil
	}

	descendants := make(map[int][]bashOwnedProcess)
	for _, row := range rows {
		if row.pid != tree.root.pid && !row.stopped {
			descendants[row.parent] = append(descendants[row.parent], row)
			if row.session == tree.root.pid {
				tree.children[row.pid] = row
			}
		}
	}
	parents := []int{tree.root.pid}
	for len(parents) != 0 {
		parent := parents[0]
		parents = parents[1:]
		for _, child := range descendants[parent] {
			tree.children[child.pid] = child
			parents = append(parents, child.pid)
		}
	}
	return nil
}

func (tree *bashProcessTree) stopDescendants(grace time.Duration) bool {
	_ = tree.observe()
	for _, child := range tree.children {
		signalBashProcess(child, syscall.SIGTERM)
	}
	if tree.waitForDescendants(grace) {
		return true
	}
	for _, child := range tree.children {
		signalBashProcess(child, syscall.SIGKILL)
	}
	return tree.waitForDescendants(grace)
}

func (tree *bashProcessTree) waitForDescendants(grace time.Duration) bool {
	deadline := time.Now().Add(grace)
	for {
		if tree.observe() == nil && len(tree.children) == 0 {
			return true
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return false
		}
		time.Sleep(min(remaining, 25*time.Millisecond))
	}
}
