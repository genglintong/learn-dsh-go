package plugin

import (
	"io/fs"
	"testing"
)

func TestDeep314Order(t *testing.T) {
	for _, row := range fixture(t).Failure {
		same(t, ClassifyInstallFailure(row[0], nil, false), row[1])
	}
	mixed := "ENOTFOUND E404"
	same(t, ClassifyInstallFailure(mixed, nil, false), "not-found")
	same(t, ClassifyInstallFailure(mixed, fs.ErrNotExist, false), "pnpm-missing")
	same(t, ClassifyInstallFailure(mixed, fs.ErrNotExist, true), "timeout")
}
