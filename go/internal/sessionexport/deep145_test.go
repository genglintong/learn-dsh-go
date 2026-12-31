package sessionexport

import (
	"testing"
)

func TestDeep145Protect(t *testing.T) {
	body := "</details>\n \t<summary>\n\t<summary>\n    <summary>\n~~~go\n<details>\n~~"
	want := "&lt;/details>\n \t&lt;summary>\n\t<summary>\n    <summary>\n~~~go\n<details>\n~~\n~~~"
	if got := protect(body, true); got != want {
		t.Fatalf("%q", got)
	}
	if got := protect("````js\n```\n</summary>", true); got != "````js\n```\n</summary>\n````" {
		t.Fatalf("%q", got)
	}
	if got := protect("<summary>\n~~~", false); got != "<summary>\n~~~\n~~~" {
		t.Fatal(got)
	}
	if got := fenced("body `x` ```", "", true); got != "````\nbody `x` ```\n````" {
		t.Fatal(got)
	}
}
