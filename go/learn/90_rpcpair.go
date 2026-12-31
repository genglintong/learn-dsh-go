package learn

// Reply.ID == 0 denotes a notification in this exercise. Request IDs are positive.
type RPCReply struct {
	ID   int
	Text string
}

func MatchReplies(requests []int, replies []RPCReply) []RPCReply {
	slots := make(map[int]int, len(requests))
	for index, id := range requests {
		slots[id] = index
	}
	ordered := make([]RPCReply, len(requests))
	for _, reply := range replies {
		index, waiting := slots[reply.ID]
		if !waiting {
			continue
		}
		ordered[index] = reply
		delete(slots, reply.ID)
	}
	return ordered
}
