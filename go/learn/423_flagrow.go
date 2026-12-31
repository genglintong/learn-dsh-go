package learn

// FileSwitch 用指针区分没有填写和显式填写 false。
// Config 代表整份文件工具配置，这个小实验只跟踪配置名。
type FileSwitch struct {
	Disabled *bool
	Config   *string
}

func FoldSwitch(changes []FileSwitch) (config string, disabled bool) {
	for _, patch := range changes {
		if patch.Disabled != nil {
			disabled = *patch.Disabled
		}
		if patch.Config != nil {
			config = *patch.Config
		}
	}
	return config, disabled
}
