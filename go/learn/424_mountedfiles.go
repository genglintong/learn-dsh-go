package learn

// FileOffer 以三个工具展示挂载结果。nil 代表沿用最小 SDK 模板。
// 显式配置缺少的开关回到文件插件自己的默认值。
func FileOffer(disabled bool, config map[string]bool) []string {
	if disabled {
		return nil
	}
	if config == nil {
		return []string{"read_image"}
	}
	var offered []string
	for _, key := range []string{"read", "readImage", "write"} {
		if flag, set := config[key]; set && !flag {
			continue
		}
		if key == "readImage" {
			key = "read_image"
		}
		offered = append(offered, key)
	}
	return offered
}
