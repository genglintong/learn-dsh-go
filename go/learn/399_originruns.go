package learn

type SourceRun struct {
	Label string
	Count int
}

// SourceRuns 把相邻同标签的行折成一段。输出顺序就是插件顺序。
func SourceRuns(labels []string) []SourceRun {
	var runs []SourceRun
	for _, label := range labels {
		last := len(runs) - 1
		if last >= 0 && runs[last].Label == label {
			runs[last].Count++
		} else {
			runs = append(runs, SourceRun{Label: label, Count: 1})
		}
	}
	return runs
}
