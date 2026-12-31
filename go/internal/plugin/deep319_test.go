package plugin

import (
	"testing"
)

func TestDeep319Concrete(t *testing.T) {
	f := fixture(t)
	same(t, BlockedBuildNames(f.Block), f.Pending)
	same(t, BlockedBuildNames("Ignored build scripts: pear, apple*, @shop/box, fruit?"), []string{"pear", "@shop/box"})
	same(t, len(BlockedBuildNames("successful build of pear")), 0)
}
