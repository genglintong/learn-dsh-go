package learn

import "strings"

// ArgumentPrefix 只处理已经选好 profile 的剩余参数。调用方拿走补丁，
// 应用拿走第一个陌生词及其后的所有参数。缺值时不提交半份结果。
func ArgumentPrefix(words []string) (patches, tail []string, ok bool) {
	for len(words) > 0 {
		word := words[0]
		var file string
		switch {
		case word == "--patch":
			if len(words) < 2 {
				return nil, nil, false
			}
			file, words = words[1], words[2:]
		case strings.HasPrefix(word, "--patch="):
			file, words = strings.TrimPrefix(word, "--patch="), words[1:]
		default:
			return patches, words, true
		}
		if file == "" {
			return nil, nil, false
		}
		patches = append(patches, file)
	}
	return patches, nil, true
}
