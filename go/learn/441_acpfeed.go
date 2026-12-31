package learn

type DeskEvent struct {
	Shop, Kind    string
	Blocks        []string
	Usage, Failed bool
}

func DeskUpdates(shop string, stream []DeskEvent) []string {
	var updates []string
	for _, e := range stream {
		if e.Shop != shop {
			continue
		}
		switch e.Kind {
		case "assistant/message":
			for _, b := range e.Blocks {
				switch b {
				case "reasoning":
					updates = append(updates, "思考")
				case "text":
					updates = append(updates, "答复")
				}
			}
			if e.Usage {
				updates = append(updates, "用量")
			}
		case "tool/call":
			updates = append(updates, "开始")
		case "tool/result":
			label := "完成"
			if e.Failed {
				label = "失败"
			}
			updates = append(updates, label)
		}
	}
	return updates
}
