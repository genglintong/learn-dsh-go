package learn

import "path"

// 使用一张虚拟目录表。键为已存在的路径，值为空时它是普通文件。
func WatchTarget(file string, dirs map[string]string) (string, bool) {
	if !path.IsAbs(file) {
		return "", false
	}
	file = path.Clean(file)
	dir, rest := path.Dir(file), path.Base(file)
	for {
		if real, ok := dirs[dir]; ok {
			if real == "" {
				return "", false
			}
			return path.Join(real, rest), true
		}
		if dir == "/" {
			return "", false
		}
		dir, rest = path.Dir(dir), path.Join(path.Base(dir), rest)
	}
}
