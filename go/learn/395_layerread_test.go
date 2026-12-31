package learn

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"
)

func Test395LayerFile(t *testing.T) {
	tree := fstest.MapFS{"blank": {}, "invalid": {Data: []byte{0xff}}, "good": {Data: []byte("[]")}}
	if _, present, err := ReadLayerFile(tree, "missing", true); present || err != nil {
		t.Error("可选层缺席")
	}
	if _, _, err := ReadLayerFile(tree, "missing", false); !errors.Is(err, fs.ErrNotExist) {
		t.Error("显式层不能跳过")
	}
	if data, present, err := ReadLayerFile(tree, "blank", true); err != nil || !present || len(data) != 0 {
		t.Error("空文件确实存在")
	}
	if _, _, err := ReadLayerFile(tree, "invalid", true); !errors.Is(err, fs.ErrInvalid) {
		t.Error("解码失败不得悄悄回退")
	}
	if data, present, err := ReadLayerFile(tree, "good", true); err != nil || !present || string(data) != "[]" {
		t.Error("完整交给 YAML 解析器")
	}
}
