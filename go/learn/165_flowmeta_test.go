package learn

import (
	"testing"
)

func Test165Title(t *testing.T) {
	if PlanTitle("", "sum", nil) != -1 || PlanTitle("order", "", nil) != -1 {
		t.Fatal("总说明")
	}
	if PlanTitle("order", "sum", []string{"quote", "", ""}) != 2 {
		t.Fatal("应报第一处空标题")
	}
	if PlanTitle("order", "sum", []string{"quote", "total"}) != 0 || PlanTitle("order", "sum", nil) != 0 {
		t.Fatal("合法说明")
	}
}
