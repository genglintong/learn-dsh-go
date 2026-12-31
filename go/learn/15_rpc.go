package learn

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// Client is a single-flight JSON-RPC client. The peer can emit notifications
// between sending a request and receiving its response.
type Client struct {
	in     *bufio.Scanner
	out    *json.Encoder
	seq    int
	Notify func(string, json.RawMessage)
}

func Connect(in io.Reader, out io.Writer) *Client {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	return &Client{in: scanner, out: json.NewEncoder(out)}
}

func (c *Client) Call(method string, params any) (json.RawMessage, error) {
	c.seq++
	id, _ := json.Marshal(c.seq)
	if err := c.out.Encode(map[string]any{"jsonrpc": "2.0", "id": c.seq, "method": method, "params": params}); err != nil {
		return nil, err
	}
	for c.in.Scan() {
		var frame struct {
			JSONRPC                   string
			ID, Result, Error, Params json.RawMessage
			Method                    string
		}
		if json.Unmarshal(c.in.Bytes(), &frame) != nil || frame.JSONRPC != "2.0" {
			return nil, errors.New("bad frame")
		}
		if frame.Method != "" && frame.ID == nil {
			if c.Notify != nil {
				c.Notify(frame.Method, frame.Params)
			}
			continue
		}
		if frame.Method != "" || !bytes.Equal(frame.ID, id) {
			return nil, errors.New("unexpected response id")
		}
		if frame.Error != nil {
			return nil, errors.New("rpc error: " + method)
		}
		if frame.Result == nil {
			return nil, errors.New("missing result")
		}
		return frame.Result, nil
	}
	if err := c.in.Err(); err != nil {
		return nil, err
	}
	return nil, io.ErrUnexpectedEOF
}
