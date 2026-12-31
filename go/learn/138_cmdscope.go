package learn

func VisibleGoal(global, local map[string]string, token string) string {
	visible := map[string]string{}
	for name, id := range global {
		visible[name] = id
	}
	for name, id := range local {
		visible[name] = id
	}
	if _, ok := visible[token]; ok {
		return token
	}
	if token != "目标" && token != "goal" {
		return ""
	}
	chosen := ""
	for name, id := range visible {
		if id == "builtin.goal" && (chosen == "" || name < chosen) {
			chosen = name
		}
	}
	return chosen
}
