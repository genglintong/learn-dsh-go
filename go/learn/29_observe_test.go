package learn

import "testing"

func Test29ReadSet(t *testing.T) {
	for _, tc := range []struct {
		observed, current int
		create            bool
		want              string
	}{
		{-1, 1, false, "FS_NOT_OBSERVED"}, {-1, 1, true, "FS_NOT_OBSERVED"}, {-1, 0, true, ""},
		{0, 0, false, "FS_NOT_FOUND"}, {0, 0, true, ""}, {0, 3, true, "FS_NOT_OBSERVED"},
		{10, 10, false, ""}, {10, 11, false, "FS_STALE_VERSION"}, {10, 0, true, "FS_STALE_VERSION"},
	} {
		seen := ReadSet{"other": 1}
		if tc.observed >= 0 {
			seen["price"] = tc.observed
		}
		n := len(seen)
		got := seen.CheckFile("price", tc.current, tc.create)
		if got != tc.want {
			t.Fatalf("读到 %d，当前 %d，期望 %q，实际 %q", tc.observed, tc.current, tc.want, got)
		}
		if len(seen) != n || tc.observed >= 0 && seen["price"] != tc.observed {
			t.Fatal("单纯检查版本不能登记一次新读取")
		}
	}
}
