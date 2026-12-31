package learn

type UpdateAt struct {
	At    int
	Value string
}

// Input times increase. The scope ends before any callback at closeAt.
func DeliverBurst(updates []UpdateAt, mode string, delay, closeAt int) []UpdateAt {
	var sent []UpdateAt
	var pending *UpdateAt
	emit := func(x UpdateAt) { sent = append(sent, x); pending = nil }
	for _, u := range updates {
		if u.At >= closeAt {
			break
		}
		if pending != nil && pending.At <= u.At {
			emit(*pending)
		}
		if mode == "debounce" {
			pending = &UpdateAt{u.At + delay, u.Value}
			continue
		}
		if len(sent) == 0 || u.At >= sent[len(sent)-1].At+delay {
			emit(u)
			continue
		}
		if mode == "both" {
			pending = &UpdateAt{sent[len(sent)-1].At + delay, u.Value}
		}
	}
	if pending != nil && pending.At < closeAt {
		emit(*pending)
	}
	return sent
}
