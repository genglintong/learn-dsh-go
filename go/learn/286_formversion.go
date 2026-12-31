package learn

type SettingVersion struct {
	Seen, Active, Auto bool
	Owner, Raw, Number int
}

func FormVersion(old, update SettingVersion) (SettingVersion, bool) {
	if !old.Seen && !update.Active {
		return old, false
	}
	if !old.Active && !update.Active {
		return old, false
	}
	changed := old.Active != update.Active || old.Owner != update.Owner || old.Raw != update.Raw
	update.Seen = true
	update.Number = old.Number
	if old.Seen && changed {
		update.Number++
	}
	return update, changed || old.Auto != update.Auto
}
