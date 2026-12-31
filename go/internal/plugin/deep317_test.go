package plugin

import (
	"strings"
	"testing"
)

func TestDeep317Rollback(t *testing.T) {
	entry := Fields{"name": "shop", "source": "shop@^1", "version": "1.0.0", "availability": "profile", "installed": true}
	p, e := PlanUpdate(entry, "shop")
	must(t, e)
	same(t, p.Kind, "registry")
	entry["source"] = "github:market/shop#" + strings.Repeat("b", 40)
	p, e = PlanUpdate(entry, "shop")
	must(t, e)
	same(t, p.Kind, "git")
	same(t, p.Origin, "github.com/market/shop#")
	for _, v := range []string{"github:market/shop#main", "another@1", "shop@npm:other", "link:./here"} {
		entry["source"] = v
		_, e = PlanUpdate(entry, "shop")
		same(t, e, ErrUnavailable)
	}
	entry["source"] = "shop@1"
	entry["readOnlyReason"] = "self"
	_, e = PlanUpdate(entry, "shop")
	same(t, e, ErrUnavailable)
}
