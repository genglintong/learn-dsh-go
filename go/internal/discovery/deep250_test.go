package discovery

import (
	"reflect"
	"testing"
)

func TestDeep250Replace(t *testing.T) {
	defaults, err := ParseOfficial(nil)
	if err != nil || defaults.Explicit || !reflect.DeepEqual(defaults.Models, Builtin()) || defaults.MaxTokens != 256000 {
		t.Fatal("没有填入内建表")
	}
	fields := map[string]any{"models": []any{}, "maxTokens": 2048, "thinking": "disabled"}
	opts, err := ParseOfficial(fields)
	if err != nil || !opts.Explicit || opts.Models == nil || len(opts.Models) != 0 || opts.MaxTokens != 2048 || opts.ReasoningEffort != "off" || len(fields) != 3 {
		t.Fatal("丢失显式空表或修改了输入")
	}
	if _, e := ParseOfficial(map[string]any{"models": nil}); e == nil {
		t.Fatal("空值被当成省略")
	}
	if _, e := ParseOfficial(map[string]any{"modelOverrides": map[string]any{}}); e == nil {
		t.Fatal("接收了另一类插件的选项")
	}
}
