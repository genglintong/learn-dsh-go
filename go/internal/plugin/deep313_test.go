package plugin

import (
	"testing"
)

func TestDeep313Private(t *testing.T) {
	home := "https://inside.example.org/"
	main := OfficialRegistry
	mirror := MirrorRegistry
	r := Registries{Resolved: &home, Registry: &main, Fallbacks: []string{mirror, main, mirror}}
	own, e := r.Plan(nil)
	must(t, e)
	same(t, own, []*string{nil})
	standard, e := r.Plan()
	must(t, e)
	same(t, standard, []*string{&main, &mirror})
	manual, e := r.Plan(&mirror)
	must(t, e)
	same(t, manual, []*string{&mirror, &main})
}
