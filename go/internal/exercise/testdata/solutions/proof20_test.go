package proof

import (
	"errors"
	"io"
	"testing"

	"dsh-lesson/harness"
	"dsh-lesson/learn"
)

func TestProof20(t *testing.T) {
	started := []harness.Activation{{Kind: "activation", Name: "a"}, {Kind: "activation", Name: "b"}}
	stop := errors.New("parent stopped")
	for _, tc := range []struct {
		names          []string
		callback, want error
		count          int
	}{
		{[]string{"b", "a"}, nil, nil, 2},
		{[]string{"b", "b"}, nil, learn.ErrNotice, 1},
		{[]string{"b"}, nil, io.ErrUnexpectedEOF, 1},
		{[]string{"b", "a"}, stop, stop, 1},
	} {
		in := make(chan harness.Settlement, len(tc.names))
		for _, name := range tc.names {
			in <- harness.NewSettlement(name, "ok", nil)
		}
		close(in)
		count := 0
		err := learn.Deliver(t.Context(), started, in, func(harness.Settlement) error { count++; return tc.callback })
		if !errors.Is(err, tc.want) || count != tc.count {
			t.Errorf("输入 %v 时回调 %d 次，错误 %v", tc.names, count, err)
		}
	}
}
