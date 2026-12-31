package learn

func GuardRun(found, valid, alive bool) string {
	if !found {
		return "直接开始"
	}
	if !valid {
		return "人工核实"
	}
	if alive {
		return "等待退出"
	}
	return "清除旧记录"
}
