package learn

// PackageUnit 的 Files 已按声明顺序排列。读取失败只淘汰本包。
type PackageUnit struct {
	Name  string
	Files []string
}

func ReadyLayers(list []PackageUnit, read func(string) (string, bool)) (active, skipped []string) {
	for _, pkg := range list {
		var pending []string
		for _, file := range pkg.Files {
			row, ok := read(file)
			if !ok {
				break
			}
			pending = append(pending, row)
		}
		if len(pending) == len(pkg.Files) && len(pending) > 0 {
			active = append(active, pending...)
		} else {
			skipped = append(skipped, pkg.Name)
		}
	}
	return active, skipped
}
