package profile

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestProfileCompose(t *testing.T) {
	var rows []struct {
		Name     string
		Layers   [][]Row
		Rows     []Row
		Warnings int
	}
	b, err := os.ReadFile("../../../tests/fixtures/profile-rows.json")
	if err != nil || json.Unmarshal(b, &rows) != nil || len(rows) < 10 {
		t.Fatal("fixture")
	}
	for _, tc := range rows {
		t.Run(tc.Name, func(t *testing.T) {
			before, _ := json.Marshal(tc.Layers)
			result, count := Compose(tc.Layers...)
			if !reflect.DeepEqual(result, tc.Rows) || count != tc.Warnings {
				t.Fatal("composition differs")
			}
			result[0]["name"] = "mutated"
			after, _ := json.Marshal(tc.Layers)
			if string(before) != string(after) {
				t.Fatal("input changed")
			}
		})
	}
}
