package mcp

import (
	"errors"
	"strings"
	"testing"
)

func TestDeep90ReplyBelongsToRequest(t *testing.T) {
	valid := frame{JSONRPC: "2.0", ID: 4, Result: fields{"name": "ruler"}}
	got, err := valid.unpack(4)
	if err != nil || got["name"] != "ruler" {
		t.Fatal("lost matching reply")
	}
	if _, err := valid.unpack(3); !errors.Is(err, errInvalid) {
		t.Fatal("reply 4 cannot close request 3")
	}
	refused := frame{JSONRPC: "2.0", ID: 4, Error: &rpcError{-32602, "unknown cursor"}}
	if _, err := refused.unpack(4); err == nil || !strings.Contains(err.Error(), "unknown cursor") {
		t.Fatal("discarded remote refusal")
	}
	valid.Error = refused.Error
	if _, err := valid.unpack(4); !errors.Is(err, errInvalid) {
		t.Fatal("accepted both result and error")
	}
}
