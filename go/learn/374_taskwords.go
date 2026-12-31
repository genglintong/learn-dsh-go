package learn

import "strings"

// TaskWords 只处理从选项区取出的正文词。空切片表示没有显式正文。
func TaskWords(args []string) (string, bool) {
	if len(args) == 0 {
		return "-", true
	}
	for _, word := range args {
		if word == "-" && len(args) > 1 {
			return "", false
		}
	}
	task := strings.Join(args, " ")
	return task, strings.TrimSpace(task) != ""
}
