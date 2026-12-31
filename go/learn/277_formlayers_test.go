package learn

import (
	"testing"
)

func Test277Layers(t *testing.T) {
	i, u := 4, 0
	if b, v, w := FormLayers(7, &i, &u); b != 4 || v != 0 || !w {
		t.Fatal("用户显式写入零值")
	}
	if b, v, w := FormLayers(7, &i, nil); b != 4 || v != 4 || w {
		t.Fatal("继承值不能伪装成用户写入")
	}
	if b, v, w := FormLayers(7, nil, nil); b != 7 || v != 7 || w {
		t.Fatal("两层都缺席才用默认值")
	}
}
