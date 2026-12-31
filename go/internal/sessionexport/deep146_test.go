package sessionexport

import (
	"testing"
)

func TestDeep146Pretty(t *testing.T) {
	raw := `{"z":"first","11":0,"8":1.0,"z":"\u003e","a":[-0,true,null],"01":"a"}`
	want := "{\n  \"8\": 1,\n  \"11\": 0,\n  \"z\": \">\",\n  \"a\": [\n    0,\n    true,\n    null\n  ],\n  \"01\": \"a\"\n}"
	if got := pretty(raw); got != want {
		t.Fatal(got)
	}
	if got := pretty("{broken"); got != "{broken" {
		t.Fatal(got)
	}
}
