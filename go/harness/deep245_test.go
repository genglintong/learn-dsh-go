package harness

import (
	"testing"
)

func TestDeep245UploadScope(t *testing.T) {
	home := t.TempDir()
	base := "https://shop.invalid/anthropic/v1"
	original := uploadIndexFor(home, base, "x-api-key", "same")
	if len(original.scope) != 64 || original != newProviderUploadIndex(home, base, "same") {
		t.Fatal("不能破坏现有索引")
	}
	for _, next := range []providerUploadIndex{uploadIndexFor(home, base, "x-dsh-auth-token", "same"), uploadIndexFor(home, base, "x-api-key", "other"), uploadIndexFor(home, base+"/other", "x-api-key", "same")} {
		if original.path != next.path || original.scope == next.scope {
			t.Fatal("索引文件共享，上传权限必须分开")
		}
	}
}
