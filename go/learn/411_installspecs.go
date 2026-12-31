package learn

import "strings"

// InstallWords 生成预查清单，不改动 pnpm 收到的参数。
func InstallWords(argv []string) []string {
	var names []string
	for _, arg := range argv {
		if strings.HasPrefix(arg, "-") {
			continue
		}
		names = append(names, arg)
	}
	if len(names) == 0 {
		return nil
	}
	switch names[0] {
	case "add", "install", "i":
		return names[1:]
	default:
		return nil
	}
}
