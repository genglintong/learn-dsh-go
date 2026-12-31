package learn

import "testing"

func Test432ErrorTicket(t *testing.T) {
	for _, ex := range []struct {
		direct []string
		want   string
	}{
		{nil, `Error: unknown tool "read"`},
		{[]string{"run_code"}, `Error: unknown tool "read"; tools you can call directly: run_code`},
		{[]string{"quote", "status"}, `Error: unknown tool "read"; tools you can call directly: quote, status`},
	} {
		r := UnknownReceipt("call-a", "read", ex.direct)
		if r.CallID != "call-a" || !r.IsError || r.Code != "UNKNOWN_TOOL" || r.Class != "ToolNotFoundError" || r.Text != ex.want {
			t.Fatalf("回执缺失或错位 %+v", r)
		}
	}
}
