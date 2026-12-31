package sessionexport

import (
	"strings"
	"testing"
)

func TestDeep150Path(t *testing.T) {
	hash := strings.Repeat("a", 64)
	item := attachment{kind: "image", id: "sha256:" + hash, media: "image/jpeg"}
	if p, ok := item.path(); !ok || p != "media/"+item.id+".jpg" {
		t.Fatal(p, ok)
	}
	item.kind = "file"
	item.name = "unit.txt"
	if p, ok := item.path(); !ok || p != "files/aa/"+hash+"/unit.txt" {
		t.Fatal(p, ok)
	}
	for _, name := range []string{"", "..", "./x", "a\\b", "CON.txt", "b|c", "x. ", "a\x00z"} {
		item.name = name
		if _, ok := item.path(); ok {
			t.Fatal(name)
		}
	}
	item.name = "ok"
	item.id = "sha256:../no"
	if _, ok := item.path(); ok {
		t.Fatal("bad digest")
	}
}
