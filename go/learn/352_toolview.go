package learn

func VisiblePluginKeys(keys []string, bundle bool) []string {
	visible := []string{}
	for _, key := range keys {
		if key == "meta" {
			continue
		}
		if bundle && (key == "update" || key == "listedByDefault") {
			continue
		}
		visible = append(visible, key)
	}
	return visible
}
