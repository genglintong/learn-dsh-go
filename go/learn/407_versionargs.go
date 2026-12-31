package learn

import "strings"

type VersionArgs struct {
	Package, Runtime string
	Risk             bool
}

// ReadVersionArgs 只读授权和撤销的语法。是否允许这一对版本，留给写入层判断。
func ReadVersionArgs(action string, words []string) (VersionArgs, bool) {
	if action != "allow-version" && action != "revoke-version" {
		return VersionArgs{}, false
	}
	var v VersionArgs
	for i := 0; i < len(words); i++ {
		word := words[i]
		switch {
		case word == "--accept-risk" && action == "allow-version" && !v.Risk:
			v.Risk = true
		case strings.HasPrefix(word, "--dsh-version=") && v.Runtime == "":
			v.Runtime = strings.TrimPrefix(word, "--dsh-version=")
			if v.Runtime == "" {
				return VersionArgs{}, false
			}
		case word == "--dsh-version" && v.Runtime == "" && i+1 < len(words):
			i++
			v.Runtime = words[i]
			if v.Runtime == "" {
				return VersionArgs{}, false
			}
		case word != "" && !strings.HasPrefix(word, "-") && v.Package == "":
			v.Package = word
		default:
			return VersionArgs{}, false
		}
	}
	return v, v.Package != "" && v.Runtime != ""
}
