package learn

import "testing"

func Test51FrontMatter(t *testing.T) {
	for _, end := range []string{"\n", "\r\n"} {
		yaml := "name: price" + end + "description: 'A --- B'" + end
		body := "run tests" + end + "---" + end + "more"
		h, b, ok := SplitSkillHeader("---" + end + yaml + "---" + end + body)
		if !ok || h != yaml || b != body {
			t.Fatalf("分隔符或正文丢失，header=%q body=%q ok=%t", h, b, ok)
		}
		t.Logf("头 %d 字节，正文 %d 字节", len(h), len(b))
	}
	if _, b, ok := SplitSkillHeader("---\nname: price\n---"); !ok || b != "" {
		t.Fatal("末行完整的分隔符也应关闭头部")
	}
	for _, bad := range []string{"---", "prefix\n---\nx\n---\ny", "---\nx\n--- more\nbody", "---\nname: price"} {
		if _, _, ok := SplitSkillHeader(bad); ok {
			t.Errorf("不能从 %q 猜出完整的头部", bad)
		}
	}
}
