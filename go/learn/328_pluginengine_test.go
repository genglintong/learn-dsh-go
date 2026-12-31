package learn

import (
	"maps"
	"testing"
)

func Test328Engine(t *testing.T) {
	deps := map[string]string{"@deepseek-ai/dsh-tools": "3", "unrelated": "7"}
	v := "2"
	if !maps.Equal(RuntimeRules(&v, deps), map[string]string{"engines.dsh": "2"}) {
		t.Fatal("显式引擎范围优先")
	}
	if !maps.Equal(RuntimeRules(nil, deps), map[string]string{"@deepseek-ai/dsh-tools": "3"}) {
		t.Fatal("缺省时只看相关同伴依赖")
	}
}
