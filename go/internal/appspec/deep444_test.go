package appspec

import (
	"slices"
	"testing"
)

func TestDeep444Stock(t *testing.T) {
	for _, ex := range []struct {
		off   Disabled
		cards bool
		want  []string
	}{
		{nil, false, []string{"dsh-doc", "office"}},
		{Disabled{"plugin-recommendations": true}, true, []string{"dsh-doc", "office", "personalized-pages"}},
		{Disabled{"creation-recommendations": true, "skill-office": true}, true, []string{"dsh-doc", "official-plugins"}},
		{Disabled{"action-cards": true}, true, []string{"dsh-doc", "office"}},
	} {
		var got []string
		for _, spec := range Stock().Skills {
			if ex.off.AllowsSkill(spec.Name, ex.cards) {
				got = append(got, spec.Name)
			}
		}
		if !slices.Equal(got, ex.want) {
			t.Fatalf("可见技能 %v", got)
		}
	}
}
