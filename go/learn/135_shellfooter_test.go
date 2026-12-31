package learn

import (
	"testing"
)

func Test135Footer(t *testing.T) {
	for _, row := range []string{"", "' + $__s)\n", "0", "2 \n", "23 \n", "2 3\n", "-1\n", "256\n", " \n", "0\nnext"} {
		got, ok := ReadPowerFooter(row)
		want, known := map[string]int{"2 \n": 2, "23 \n": 23, "0\nnext": 0}[row]
		if ok != known || known && got != want {
			t.Fatal(row, got, ok)
		}
	}
}
