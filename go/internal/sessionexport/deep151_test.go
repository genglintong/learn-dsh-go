package sessionexport

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"testing"
)

func TestDeep151Copy(t *testing.T) {
	data := bytes.Repeat([]byte("x"), 170000)
	digest := fmt.Sprintf("sha256:%x", sha256.Sum256(data))
	var out bytes.Buffer
	n := int64(len(data))
	if err := copyFile(t.Context(), &out, bytes.NewReader(data), digest, n); err != nil || !bytes.Equal(data, out.Bytes()) {
		t.Fatal(err)
	}
	for _, size := range []int64{n - 1, n + 1} {
		if copyFile(t.Context(), io.Discard, bytes.NewReader(data), digest, size) == nil {
			t.Fatal(size)
		}
	}
	if copyFile(t.Context(), io.Discard, bytes.NewReader(data), "bad", n) == nil {
		t.Fatal("summary mismatch")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := copyFile(ctx, io.Discard, bytes.NewReader(data), digest, n); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
