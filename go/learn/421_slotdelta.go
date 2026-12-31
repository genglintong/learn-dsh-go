package learn

// SlotStep 把整份文件工具配置简写成一个名字。
// Base 表示内置层，Create 表示这一行创建目标，Name 为空表示没有名称断言。
type SlotStep struct {
	Base, Create bool
	Name, Config string
}

func SlotDelta(steps []SlotStep) (baseline, effective string, changed bool) {
	var target string
	for _, step := range steps {
		if step.Base && step.Create {
			target = step.Name
		}
		if target == "" || step.Name != "" && step.Name != target {
			continue
		}
		if step.Base {
			baseline = step.Config
		}
		effective = step.Config
	}
	return baseline, effective, baseline != effective
}
