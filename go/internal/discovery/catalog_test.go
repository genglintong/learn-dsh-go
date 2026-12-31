package discovery

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"
)

func TestCatalog(t *testing.T) {
	raw, err := os.ReadFile("../../../tests/fixtures/directory.json")
	var cases []struct {
		Name      string
		Body      json.RawMessage
		Overrides Overrides
		Expect    struct {
			Failure                 string
			Skipped, OverrideErrors int
			Offered, Resolution     []string
			Models                  map[string]map[string]any
			Badges, Refusals        map[string]any
		}
	}
	if err != nil || json.Unmarshal(raw, &cases) != nil || len(cases) < 10 {
		t.Fatal("fixture")
	}
	if dst, e := ModelListingURL("https://shop.invalid/anthropic/v1"); e != nil || dst != "https://shop.invalid/models" {
		t.Fatal("listing URL")
	}
	asMap := func(v any) map[string]any {
		data, _ := json.Marshal(v)
		var m map[string]any
		_ = json.Unmarshal(data, &m)
		return m
	}
	ids := func(models []Model) []string {
		out := []string{}
		for _, v := range models {
			out = append(out, v.ID)
		}
		return out
	}
	for _, r := range cases {
		t.Run(r.Name, func(t *testing.T) {
			var listing *Listing
			var e error
			if r.Body != nil {
				listing, e = Parse(r.Body)
			}
			want := r.Expect
			if want.Failure != "" {
				if e == nil || e.Error() != want.Failure {
					t.Fatal("expected failure")
				}
				return
			}
			if e != nil || listing != nil && listing.Skipped != want.Skipped {
				t.Fatal("parse")
			}
			c := Resolve(listing, Builtin(), r.Overrides, 2048, Version)
			if !slices.Equal(ids(c.Offered), want.Offered) || want.Resolution != nil && !slices.Equal(ids(c.Resolution), want.Resolution) {
				t.Error("offered or resolved", ids(c.Offered), ids(c.Resolution))
			}
			if len(c.OverrideErrors) != want.OverrideErrors {
				t.Error("overrides", len(c.OverrideErrors))
			}
			for _, pair := range []struct{ got, want map[string]any }{{asMap(c.Badges), want.Badges}, {asMap(c.Refusals), want.Refusals}} {
				if len(pair.got) != len(pair.want) || len(pair.got) > 0 && !reflect.DeepEqual(pair.got, pair.want) {
					t.Error("badges or refusals")
				}
			}
			for id, fields := range want.Models {
				actual := asMap(c.Find(id))
				for k, v := range fields {
					if !reflect.DeepEqual(actual[k], v) {
						t.Error(id, k)
					}
				}
			}
			if c.Refusal("passthrough") != "" {
				t.Fatal("unlisted model refused")
			}
		})
	}
}
