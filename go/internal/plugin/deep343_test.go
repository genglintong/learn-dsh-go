package plugin

import (
	"testing"
)

func TestDeep343InstallID(t *testing.T) {
	v := func(deps Fields) manifestView { return manifestView{data: Fields{"dependencies": deps}} }
	old := v(Fields{"pear": "1"})
	next := v(Fields{"pear": "1", "fruit": "2"})
	k, e := installedName(old, next, "pear")
	must(t, e)
	same(t, k, "fruit")
	k, e = installedName(old, old, "pear")
	must(t, e)
	same(t, k, "pear")
	_, e = installedName(old, v(Fields{"pear": "2", "fruit": "2"}), "pear")
	same(t, errorCode(e), "ambiguous-install")
}
