package harness

import "testing"

func TestDeep432UnknownReceiptShapes(t *testing.T) {
	sdk, _ := NewSDKRegistry("")
	for _, ex := range []struct {
		direct []string
		want   string
	}{
		{nil, `Error: unknown tool "read"`},
		{[]string{"run_code"}, `Error: unknown tool "read"; tools you can call directly: run_code`},
		{[]string{"quote", "status"}, `Error: unknown tool "read"; tools you can call directly: quote, status`},
	} {
		got := sdk.unknown("read", ex.direct...)
		if got.code != "UNKNOWN_TOOL" || got.text != ex.want || got.detail == nil || got.detail.ErrorName != "ToolNotFoundError" || !got.detail.OmitErrorReason || got.detail.Text != got.text || got.detail.Code != got.code {
			t.Fatalf("SDK lost message or classification: %#v", got)
		}
	}
	course, _ := NewRegistry("")
	if got := course.unknown("read"); got.code != "unknown_tool" || got.detail != nil {
		t.Fatal("the teaching wire format changed")
	}
}
