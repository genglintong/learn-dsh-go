package credentials

import (
	"testing"
)

func TestDeep213Receipt(t *testing.T) {
	for _, row := range []struct {
		withdrawn bool
		fault     error
		written   bool
		status    string
		want      error
	}{
		{false, nil, true, Authorized, nil}, {true, ErrFlow, false, Cancelled, nil}, {false, ErrDeclined, false, Cancelled, nil},
		{false, ErrFlow, true, "", ErrFlow}, {false, nil, false, "", ErrNotCommitted}} {
		status, e := outcome(row.withdrawn, row.fault, row.written)
		if status != row.status || e != row.want {
			t.Fatal("结算与写入证据不符", row)
		}
	}
}
