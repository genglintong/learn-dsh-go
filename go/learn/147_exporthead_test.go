package learn

import (
	"testing"
)

func Test147Status(t *testing.T) {
	for _, method := range []string{"GET", "HEAD"} {
		for _, c := range []struct {
			ok, found, broken bool
			want              int
		}{{true, true, false, 200}, {false, false, false, 400}, {true, false, false, 404}, {true, false, true, 500}} {
			if status, body := ExportResponse(method, c.ok, c.found, c.broken); status != c.want || body != (method == "GET") {
				t.Fatal(status, body)
			}
		}
	}
}
