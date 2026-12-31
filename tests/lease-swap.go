// Included only in the SDK test binary by go build -overlay.
package filelock

import (
	"os"
	"strconv"
	"sync/atomic"
)

var attempts atomic.Int32

func openTestLease(path string, flags int, perm os.FileMode) (*os.File, error) {
	f, err := os.OpenFile(path, flags, perm)
	if err != nil || path != os.Getenv("DSH_TEST_LEASE_PATH") {
		return f, err
	}
	order := int(attempts.Add(1))
	changes, _ := strconv.Atoi(os.Getenv("DSH_TEST_LEASE_CHANGES"))
	if err = os.WriteFile(path+".opens", make([]byte, order), 0600); err == nil && order <= changes {
		err = os.Rename(path, path+".old-"+strconv.Itoa(order))
		if err == nil && os.Getenv("DSH_TEST_LEASE_MODE") == "replace" {
			var replacement *os.File
			if replacement, err = os.OpenFile(path, os.O_CREATE|os.O_EXCL, 0600); err == nil {
				err = replacement.Close()
			}
		}
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}
