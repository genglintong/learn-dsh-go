package learn

func InstallOutcome(installed, enable, hot bool) string {
	if !installed {
		return "恢复清单"
	}
	if !enable {
		return "已安装未选中"
	}
	if !hot {
		return "已选中待重启"
	}
	return "已选中待核实"
}
