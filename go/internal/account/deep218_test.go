package account

import (
	"testing"
)

func TestDeep218Envelope(t *testing.T) {
	raw, e := envelope([]byte(`{"code":0,"data":{"biz_code":0,"biz_data":{"price":17}}}`), true)
	if e != nil || string(raw) != `{"price":17}` {
		t.Fatal("读取内层数据")
	}
	for _, v := range []string{`{"code":0,"data":{}}`, `{"data":{"biz_code":0}}`, `{"code":0,"data":{"biz_code":1}}`, `{"code":40003}`} {
		if _, e := envelope([]byte(v), false); e != ErrProtocol {
			t.Fatal("丢失状态码和业务失败都不能当成功")
		}
	}
	if _, e := envelope([]byte(`{"code":40003}`), true); e != errRejected {
		t.Fatal("携带授权时才失效")
	}
}
