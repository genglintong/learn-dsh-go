package learn

import "strings"

func RuntimeRules(engine *string, peers map[string]string) map[string]string {
	if engine != nil {
		return map[string]string{"engines.dsh": *engine}
	}
	out := map[string]string{}
	for name, v := range peers {
		if name == "@deepseek-ai/dsh" || strings.HasPrefix(name, "@deepseek-ai/dsh-") {
			out[name] = v
		}
	}
	return out
}
