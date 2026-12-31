package learn

type LogAck struct {
	Scope               string
	Format, At, Through int
}

func ConfirmedLog(scope string, format int, acks []LogAck) int {
	through := -1
	for _, ack := range acks {
		if ack.Scope != scope || ack.Format != format {
			continue
		}
		if ack.Through < 0 || ack.Through >= ack.At {
			continue
		}
		through = max(through, ack.Through)
	}
	return through
}
