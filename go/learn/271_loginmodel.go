package learn

type LoginModel struct{ Provider, Model, Effort string }

func LoginSelection(configured bool, saved LoginModel, models []LoginModel) (LoginModel, string) {
	if configured {
		return saved, "保留"
	}
	if len(models) == 0 {
		return saved, "无可用模型"
	}
	for _, m := range models {
		if m.Provider == saved.Provider && m.Model == saved.Model {
			return saved, "保留"
		}
	}
	return models[0], "保存"
}
