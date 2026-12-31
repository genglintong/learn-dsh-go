package web

import (
	"testing"
)

func TestDeep101Hidden(t *testing.T) {
	for _, attr := range []string{`hidden`, `aria-hidden="True"`, `style="margin:1px; DISPLAY:none!important"`, `style="visibility: collapse"`} {
		body := `<h1>Shop</h1><p ` + attr + `><b>旧价</b></p><p style="color:red">单价 <em>7</em></p>`
		if got := markdown(body); got != "# Shop\n\n单价 _7_" {
			t.Errorf("属性 %s 的可见正文为 %q", attr, got)
		}
	}
	if got := markdown(`<p aria-hidden="false">看得见</p><div style="display:none-block">保留</div><script>skip</script>`); got != "看得见\n\n保留" {
		t.Fatalf("可见性误判 %q", got)
	}
}
