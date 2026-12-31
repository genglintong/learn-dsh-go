package learn

import "strings"

// PluginTail 接收 plugin 之后的参数。帮助由外层处理，本函数只找配置和转交点。
func PluginTail(words []string) (name string, tail []string, ok bool) {
	for len(words) > 0 {
		flag, value, joined := strings.Cut(words[0], "=")
		if flag != "--profile" {
			return name, words, name != ""
		}
		if name != "" {
			return "", nil, false
		}
		words = words[1:]
		if !joined {
			if len(words) == 0 {
				return "", nil, false
			}
			value, words = words[0], words[1:]
		}
		if value == "" || strings.EqualFold(value, "desktop") {
			return "", nil, false
		}
		name = value
	}
	return "", nil, false
}
