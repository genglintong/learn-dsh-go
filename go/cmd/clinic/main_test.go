package main

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"dsh-lesson/harness"
)

type atModel func([]harness.Message, []harness.ToolDefinition) harness.Message

func (m atModel) Complete(_ context.Context, msg []harness.Message, defs []harness.ToolDefinition) (harness.Message, error) {
	return m(msg, defs), nil
}

func TestClinic(t *testing.T) {
	for _, action := range []string{"edit", "apply_patch"} {
		t.Run(action, func(t *testing.T) {
			var log bytes.Buffer
			count := 0
			script := fixture{action: action}
			model := atModel(func(in []harness.Message, defs []harness.ToolDefinition) harness.Message {
				count++
				var names []string
				for _, def := range defs {
					names = append(names, def.Function.Name)
				}
				slices.Sort(names)
				if !slices.Equal(names, []string{action, "read"}) {
					t.Fatal("不能把实验以外的默认工具交给模型", names)
				}
				for _, m := range in {
					if strings.Contains(m.Content, "dsh-clinic-") || strings.Contains(m.Content, "/var/") {
						t.Fatal("真实路径不能发送给外部模型")
					}
				}
				response, _ := script.Complete(t.Context(), in, defs)
				return response
			})
			if err := clinic(t.Context(), model, action, &log); err != nil {
				t.Fatal(err)
			}
			if count != 6 || strings.Count(log.String(), "FS_STALE_VERSION") != 1 || !strings.Contains(log.String(), "Total(3) = 21") {
				t.Errorf("缺少独立验收或重读，请求 %d 次", count)
			}
		})
	}
}

func TestClinicCannotTrustAClaim(t *testing.T) {
	var log bytes.Buffer
	model := atModel(func([]harness.Message, []harness.ToolDefinition) harness.Message {
		return harness.Message{Role: "assistant", Content: "all tests passed"}
	})
	if !errors.Is(clinic(t.Context(), model, "edit", &log), errMissingProof) {
		t.Fatal("模型声称完成时仍必须查调用顺序和代码")
	}
}

func TestClinicNoExtraTarget(t *testing.T) {
	for _, p := range []string{"*** Add File: price.go\n+new", "*** Delete File: price.go", "*** Update File: price.go\n*** Move to: new.go\n+text", "*** Update File: price.go\n+ok\n*** Delete File: b", "*** Update File: ../price.go\n+ok"} {
		if allowed("apply_patch", map[string]any{"input": "*** Begin Patch\n" + p + "\n*** End Patch"}) {
			t.Fatal("不允许其他副作用")
		}
	}
}
