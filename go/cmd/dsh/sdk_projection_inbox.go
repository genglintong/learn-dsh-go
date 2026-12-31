package main

import "dsh-lesson/internal/projection"

func emptyInboxCheckpoint() any {
	return cellObject{"queues": cellObject{"next-step": []any{}, "next-turn": []any{}}, "claim": cellObject{"pending": []any{}, "interrupted": []any{}}}
}
func validInboxCheckpoint(v any) bool {
	s := cellMap(v)
	q := cellMap(s["queues"])
	c := cellMap(s["claim"])
	for _, list := range []any{q["next-turn"], q["next-step"], c["pending"], c["interrupted"]} {
		if !cellList(list) {
			return false
		}
		for _, m := range cellArray(list) {
			if !cellNonempty(cellMap(m)["id"]) {
				return false
			}
		}
	}
	return true
}
func foldCheckpointInbox(v any, e projection.Event) (any, error) {
	s := cellMap(v)
	q := cellMap(s["queues"])
	claim := cellMap(s["claim"])
	pending := cellArray(claim["pending"])
	switch e.Type {
	case "agent/inbox/spliced":
		target, _ := e.Data["target"].(string)
		if target != "next-step" && target != "next-turn" {
			return nil, projection.ErrState
		}
		items := cellArray(q[target])
		start, count := cellInt(e.Data["start"]), cellInt(e.Data["removedCount"])
		if start < 0 || start > len(items) || count < 0 || count > len(items)-start {
			return nil, projection.ErrState
		}
		added := cellArray(e.Data["inserted"])
		removed := items[start : start+count]
		next := append([]any{}, items[:start]...)
		next = append(next, added...)
		q[target] = append(next, items[start+count:]...)
		seen := map[string]bool{}
		for _, key := range []string{"next-turn", "next-step"} {
			for _, msg := range cellArray(q[key]) {
				id, _ := cellMap(msg)["id"].(string)
				if id == "" || seen[id] {
					return nil, projection.ErrState
				}
				seen[id] = true
			}
		}
		if e.Data["outcome"] != "canceled" {
			claim["pending"] = append(pending, removed...)
			break
		}
		discarded := map[string]bool{}
		for _, msg := range removed {
			id, _ := cellMap(msg)["id"].(string)
			discarded[id] = true
		}
		for _, msg := range added {
			id, _ := cellMap(msg)["id"].(string)
			delete(discarded, id)
		}
		for _, key := range []string{"pending", "interrupted"} {
			kept := []any{}
			for _, msg := range cellArray(claim[key]) {
				id, _ := cellMap(msg)["id"].(string)
				if !discarded[id] {
					kept = append(kept, msg)
				}
			}
			claim[key] = kept
		}
	case "step/start":
		claim["pending"] = []any{}
	case "turn/end":
		claim["pending"] = []any{}
		claim["interrupted"] = []any{}
		if cellMap(e.Data["reason"])["kind"] == "interrupted" {
			claim["interrupted"] = pending
		}
	case "session/end-seed":
		if e.Data["inherited"] == true {
			claim["pending"] = []any{}
			claim["interrupted"] = []any{}
		}
	}
	return s, nil
}
