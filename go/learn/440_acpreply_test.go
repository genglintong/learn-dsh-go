package learn

import "testing"

func Test440AnswerOnce(t *testing.T) {
	for _, row := range [][3]string{{"selected", "allow-once", "allowed-once"}, {"selected", "always", "rejected"}, {"cancelled", "allow-once", "cancelled"}, {"unknown", "allow-once", "rejected"}} {
		m := map[string]string{"r1": "save", "r2": "edit"}
		call, choice := AnswerOnce(m, "r1", row[0], row[1])
		if call != "save" || choice != row[2] || len(m) != 1 || m["r2"] != "edit" {
			t.Fatalf("等待表或选择不符 %s %s", call, choice)
		}
		if call, choice = AnswerOnce(m, "r1", "selected", "allow-once"); call != "" || choice != "" {
			t.Fatal("重复收到授权")
		}
	}
}
