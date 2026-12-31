package learn

import (
	"testing"
)

func Test245Scope(t *testing.T) {
	base := UploadOwner{"shop", "account", "small", 1}
	if !ShareUpload(base, base) {
		t.Fatal("同一图片版本重复上传")
	}
	for _, other := range []UploadOwner{{"shop", "key", "small", 1}, {"shop", "account", "small", 2}, {"shop", "account", "large", 1}, {"backup", "account", "small", 1}} {
		if ShareUpload(base, other) {
			t.Fatal("错误复用远端文件")
		}
	}
}
