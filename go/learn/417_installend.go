package learn

// FinishPluginRun 从 pnpm 已经结束的那一刻开始。
// repair 要恢复清单、锁文件和安装树。activate 只负责检查平台和提交启用顺序。
func FinishPluginRun(exit int, verify, repair, activate func() error) (int, string) {
	if exit != 0 {
		return exit, "child"
	}
	if verify() != nil {
		if repair() != nil {
			return 1, "repair-failed"
		}
		return 1, "restored"
	}
	if activate() != nil {
		return 1, "installed-only"
	}
	return 0, "accepted"
}
