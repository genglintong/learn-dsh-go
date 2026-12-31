package credentials

import (
	"testing"
)

func TestDeep252Access(t *testing.T) {
	var candidate string
	read := func(name string) string {
		switch name {
		case "DSH_MODEL_KEY_REFS":
			return ""
		case DefaultRef, "DSH_MODEL_STORE_API_KEY":
			return candidate
		default:
			t.Fatal("不得先读后验")
		}
		return ""
	}
	if _, _, e := ModelAccess("OTHER", read); e == nil {
		t.Fatal("越权引用必须失败")
	}
	for raw, code := range map[string]string{"": "MISSING_CREDENTIAL", "   ": "INVALID_CREDENTIAL", "two words": "INVALID_CREDENTIAL", "\t sample\n": ""} {
		candidate = raw
		for _, name := range []string{"", "DSH_MODEL_STORE_API_KEY"} {
			value, why, err := ModelAccess(name, read)
			if err != nil || why != code || code == "" && value != "sample" || code != "" && value != "" {
				t.Fatal("来源分类或值清理错误")
			}
		}
	}
}
