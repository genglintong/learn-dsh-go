package main

import (
	"dsh-lesson/internal/sessionquery"
	"fmt"
)

// No session directory is needed for the first exercise.
func demoSource() sessionquery.Object {
	type row = sessionquery.Object
	header := row{"version": 4, "id": "alpha", "createdAt": 10, "cwd": "/src", "isSeeded": false, "delegationDepth": 0}
	user := func(seq int, phrase string, source int) row {
		e := row{"type": "user/message", "time": 10 + seq, "seq": seq, "surfaceOp": "append", "data": row{"role": "user", "id": fmt.Sprintf("line-%d", seq), "source": row{"kind": "user"}, "content": []row{{"type": "text", "text": phrase}}}}
		if source >= 0 {
			e["surfaceOp"] = row{"op": "replace", "startSeq": source, "endSeq": source}
			e["sourceEventSeqs"] = []int{source}
		}
		return e
	}
	events := []row{user(0, "blue apple apple", -1), {"type": "session/end-seed", "time": 11, "seq": 1, "data": row{}}, user(2, "green apple", 0), user(3, "small apple", -1), {"type": "todo/write", "time": 14, "seq": 4, "data": row{"todos": []row{{"status": "pending", "content": "apple receipt"}}}}, user(5, "apple", 2)}
	return row{"header": header, "events": events}
}
