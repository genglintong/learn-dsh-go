package headless

import (
	"bytes"
	"encoding/json"
	"io"
	"reflect"
	"strings"
	"testing"
)

type sampleRun struct {
	t   *testing.T
	p   Projection
	out bytes.Buffer
	seq int
}

func newSampleRun(t *testing.T) *sampleRun {
	x := &sampleRun{t: t}
	x.p = Projection{JSON: true, ID: "lead", Out: &x.out, Diagnostic: io.Discard}
	if err := x.p.Begin("/work", 0); err != nil {
		t.Fatal(err)
	}
	x.send("turn/start", Fields{"turn": 1})
	x.send("step/start", Fields{"turn": 1, "step": 1})
	return x
}
func (x *sampleRun) emit(id, kind string, data Fields, appendOnly bool) {
	x.t.Helper()
	raw, err := json.Marshal(data)
	if err != nil {
		x.t.Fatal(err)
	}
	x.seq++
	if err = x.p.Observe(id, x.seq, kind, raw, appendOnly); err != nil {
		x.t.Fatal(err)
	}
}
func (x *sampleRun) send(kind string, d Fields) { x.emit("lead", kind, d, true) }
func (x *sampleRun) rows() []Fields {
	x.t.Helper()
	var rows []Fields
	for _, line := range bytes.Split(bytes.TrimSpace(x.out.Bytes()), []byte{'\n'}) {
		var v Fields
		if json.Unmarshal(line, &v) != nil {
			x.t.Fatal("incomplete JSON frame")
		}
		rows = append(rows, v)
	}
	return rows
}
func (x *sampleRun) last() Fields {
	rows := x.rows()
	return rows[len(rows)-1]
}

func sampleUsage(input int) Fields {
	return Fields{"type": "chunk", "time": 0, "chunk": Fields{"type": "usage", "usage": Fields{"inputTokens": input, "outputTokens": 1}}}
}
func TestHeadlessRetryUsage(t *testing.T) {
	x := newSampleRun(t)
	u := sampleUsage(3)
	m := dict(dict(u["chunk"])["usage"])
	m["totalTokens"], m["cacheReadTokens"] = 4, 2
	x.send("assistant/attempt", Fields{"stream": []any{sampleUsage(40), u}})
	x.send("assistant/message", Fields{"usage": Fields{"inputTokens": 9, "outputTokens": 1, "totalTokens": 10, "reasoningTokens": 3}})
	x.send("step/end", Fields{"turn": 1, "step": 1})
	if !reflect.DeepEqual(x.last()["usage"], Fields{"inputTokens": 12.0, "outputTokens": 2.0, "totalTokens": 14.0}) {
		t.Fatal("sum the latest sample per attempt, retain only shared fields")
	}
}
func TestHeadlessIncompleteUsage(t *testing.T) {
	x := newSampleRun(t)
	x.send("assistant/attempt", Fields{"stream": []any{}})
	x.send("assistant/message", Fields{"stream": []any{sampleUsage(8)}})
	x.send("step/end", Fields{"turn": 1, "step": 1})
	if _, ok := x.last()["usage"]; ok {
		t.Fatal("partial total")
	}
	x.send("step/start", Fields{"turn": 1, "step": 2})
	x.send("assistant/message", Fields{"stream": []any{sampleUsage(7)}})
	x.send("step/end", Fields{"turn": 1, "step": 2})
	if !reflect.DeepEqual(x.last()["usage"], Fields{"inputTokens": 7.0, "outputTokens": 1.0}) {
		t.Fatal("step accumulator was not reset")
	}
}
func TestHeadlessCallAndResult(t *testing.T) {
	x := newSampleRun(t)
	for raw, want := range map[string]any{"": Fields{}, "[3]": []any{3.0}, "[1e400]": "[1e400]", "{": "{"} {
		x.send("tool/call", Fields{"callId": "buy", "name": "stock", "arguments": raw})
		if !reflect.DeepEqual(x.last()["input"], want) {
			t.Fatal("incorrect argument projection")
		}
	}
	data := Fields{"message": Fields{"toolCallId": "buy", "content": []any{Fields{"type": "text", "text": "se"}, Fields{"type": "image"}, Fields{"type": "text", "text": "ven"}}}}
	n := len(x.rows())
	x.emit("other", "tool/result", data, true)
	x.emit("lead", "tool/result", data, false)
	x.send("tool/result", data)
	if len(x.rows()) != n+1 || !reflect.DeepEqual(x.last(), Fields{"type": "tool_result", "callId": "buy", "status": "completed", "result": "seven"}) {
		t.Fatal("publish only an appended root result")
	}
}
func sampleBound(t *testing.T, e Fields) Fields {
	t.Helper()
	raw, err := BoundLine(e)
	var v Fields
	if err != nil || len(raw) > 32768 || !bytes.HasSuffix(raw, []byte{'\n'}) || json.Unmarshal(raw, &v) != nil {
		t.Fatal("invalid bounded line")
	}
	return v
}
func TestHeadlessStringAndDepth(t *testing.T) {
	var nest any = "kept"
	for i := 0; i < 70; i++ {
		nest = []any{nest}
	}
	row := sampleBound(t, Fields{"type": "inspect", "nest": nest, strings.Repeat("货", 3000): "one", "__proto__": "two"})
	if row["truncated"] != true || row[strings.Repeat("货", 2730)] != "one" || row["__proto__"] != "two" {
		t.Fatal("keys")
	}
	v := row["nest"]
	for i := 0; i < 63; i++ {
		if len(items(v)) != 1 {
			t.Fatal("depth")
		}
		v = items(v)[0]
	}
	if v != "[truncated: depth]" {
		t.Fatal("missing depth marker")
	}
}
func TestHeadlessByteBudget(t *testing.T) {
	a := strings.Repeat("x", 8000)
	input := []any{a, a, a, "", strings.Repeat("b", 1000)}
	event := Fields{"type": "tool_call", "other": nil, "input": input}
	base, _ := encode(event)
	input[3] = strings.Repeat("b", 32768-len(base))
	if raw, err := BoundLine(event); err != nil || len(raw) != 32768 {
		t.Fatal("exactly one line including LF")
	}
	input[3] = str(input[3]) + "c"
	if !reflect.DeepEqual(sampleBound(t, event), Fields{"type": "tool_call", "truncated": true, "other": nil}) {
		t.Fatal("scalar fallback")
	}
	if !reflect.DeepEqual(sampleBound(t, Fields{"type": "tool_call", "a": a, "b": a, "c": a, "d": a, "e": a}), Fields{"type": "tool_call", "truncated": true}) {
		t.Fatal("type fallback")
	}
}
