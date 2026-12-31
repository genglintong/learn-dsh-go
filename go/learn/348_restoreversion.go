package learn

func UpgradeSequence(hot, failed, appliedStage bool) []string {
	steps := []string{"校验"}
	if hot {
		steps = append(steps, "卸载旧版")
	}
	steps = append(steps, "安装新版")
	if hot && failed {
		if appliedStage {
			steps = append(steps, "卸载新版")
		}
		steps = append(steps, "恢复旧版")
	}
	return steps
}
