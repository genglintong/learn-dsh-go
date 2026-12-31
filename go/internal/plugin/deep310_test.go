package plugin

import (
	"strings"
	"testing"
)

func TestDeep310Origin(t *testing.T) {
	base := "github:market/stock.git#"
	rev := strings.Repeat("b", 40)
	other := strings.Repeat("c", 40)
	same(t, PinnedGitOrigin(base+rev+"&path:/fruit/"), "github.com/market/stock#fruit")
	same(t, PinnedGitOrigin(base+"path:fruit&"+other), "github.com/market/stock#fruit")
	for _, v := range []string{rev + "&" + other, rev + "&path:a&path:b", rev[:8], "main", "path:fruit"} {
		same(t, PinnedGitOrigin(base+v), "")
	}
}
