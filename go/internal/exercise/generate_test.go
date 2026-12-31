package exercise

import (
	"bytes"
	"testing"
)

func TestStarterRetainsNamedImports(t *testing.T) {
	source := []byte("package demo\nimport (\nyaml \"go.yaml.in/yaml/v3\"\n\"strings\"\n)\nfunc decode(b []byte,v any)error{return yaml.Unmarshal(b,v)}\nfunc check(s string)string{return strings.TrimSpace(s)}")
	starter, err := (Chapter{Function: "check", initial: "return s"}).Starter(source)
	if err != nil || !bytes.Contains(starter, []byte("yaml \"go.yaml.in/yaml/v3\"")) || bytes.Contains(starter, []byte("\"strings\"")) {
		t.Errorf("练习需要保留命名导入，只去掉未用的 strings，err=%v\n%s", err, starter)
	}
}

func TestStarterRetainsVersionedImport(t *testing.T) {
	source := []byte(`package demo
import (
 "github.com/tdewolff/parse/v2"
 "example.org/drop/v3"
)
func decode(s string)any{return parse.NewInputString(s)}
func check(s string)string{return drop.Trim(s)}`)
	starter, err := (Chapter{Function: "check", initial: "return s"}).Starter(source)
	if err != nil || !bytes.Contains(starter, []byte("parse/v2")) || bytes.Contains(starter, []byte("drop/v3")) {
		t.Fatalf("导入路径的主版本号不总是包名，err=%v\n%s", err, starter)
	}
}
