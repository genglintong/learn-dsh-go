package learn

import (
	"slices"
	"testing"
)

func Test313Plan(t *testing.T) {
	known := []string{"main", "mirror", "backup", "mirror"}
	if !slices.Equal(RegistryFallback("private", known), []string{"private"}) {
		t.Fatal("不能外发陌生包名")
	}
	if !slices.Equal(RegistryFallback("mirror", known), []string{"mirror", "main", "backup"}) {
		t.Fatal("从所选入口出发再稳定去重")
	}
}
