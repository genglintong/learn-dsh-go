package settings

import (
	"errors"
	"testing"
)

func TestDeep289Control(t *testing.T) {
	f := load(t)
	ctrl := Controller{Forms: f.Forms}
	request := Request{NS: ns, Patch: Fields{"score": 6, "wrap": "paper"}, ExpectedRevision: rev(0)}
	d, e := ctrl.Write(t.Context(), "update", request)
	if e != nil {
		t.Fatal("应该成功")
	}
	eq(t, d.Revision, 1)
	eq(t, d.Value["score"], 6)
	if _, ok := d.Value["wrap"]; ok {
		t.Fatal("只写字段被带回")
	}
	_, e = ctrl.Write(t.Context(), "update", request)
	var remote *RemoteError
	if !errors.As(e, &remote) || remote.Code != "settings/conflict" {
		t.Fatal("冲突与输入错误不同")
	}
	eq(t, remote.Details, Fields{"ns": ns, "expected": 0, "actual": 1})
}
