package learn

import "strings"

func ArchiveKey(kind, id, name string) string {
	if id == "" || strings.ContainsRune(id, 0) {
		return ""
	}
	if kind == "image" {
		return "image\x00" + id
	}
	if kind != "file" || name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
		return ""
	}
	return "file\x00" + id + "\x00" + name
}
