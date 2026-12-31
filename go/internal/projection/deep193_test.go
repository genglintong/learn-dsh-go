package projection

import (
	"testing"
)

func TestDeep193Cells(t *testing.T) {
	good := []byte(`{"identity":{"createdAt":23},"rows":{"title":{"ver":1,"seq":-1,"val":null}}}`)
	if !checkpoint(good) {
		t.Fatal("空标题可恢复")
	}
	for _, bad := range []string{
		`{"identity":{"createdAt":23},"rows":{"title":{"ver":1,"seq":0}}}`,
		`{"identity":{"createdAt":23},"rows":{"title":{"ver":1,"seq":-2,"val":null}}}`,
		`{"identity":{"createdAt":23},"rows":{"title":{"ver":1.5,"seq":0,"val":"basket"}}}`,
		`{"identity":{"createdAt":"23"},"rows":{}}`,
		`{"identity":{"createdAt":23,"isSeeded":1},"rows":{}}`} {
		if checkpoint([]byte(bad)) {
			t.Fatal("检查点形状错误")
		}
	}
}
