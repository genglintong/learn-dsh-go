package learn

type DeskRow struct {
	ID, Package, LocalValue string
	Off, Declared           bool
}
type DeskRowInfo struct{ ID, State string }

func ListDeskRows(rows []DeskRow, name string, offset, limit int) ([]DeskRowInfo, int) {
	var out []DeskRowInfo
	for _, r := range rows {
		if name != "" && name != r.Package {
			continue
		}
		state := "absent"
		if r.Off {
			state = "inactive"
		} else if r.Declared {
			state = "schema"
		}
		row := DeskRowInfo{ID: "include:" + r.ID, State: state}
		out = append(out, row)
	}
	start := min(max(0, offset), len(out))
	end := start + min(max(0, limit), len(out)-start)
	return out[start:end], len(out)
}
