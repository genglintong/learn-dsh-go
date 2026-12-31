package learn

// 文件时间用毫秒表示。空标记表示文件不存在或上次尚未读到。
func ModuleStale(then, now string, known bool, modified, sampled int) bool {
	if now == "" {
		return true
	}
	if known {
		return now != then
	}
	return modified >= sampled-2000
}
