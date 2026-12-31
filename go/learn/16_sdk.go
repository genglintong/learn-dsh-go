package learn

import (
	"encoding/json"
	"errors"
)

type TurnProof struct {
	Accepted  bool
	Matched   bool
	Completed bool
	Events    []string
}

// Drive uses a fresh scripted SDK process. The receipt and its user event
// can arrive in either order, so join them by message ID only after wait.
func Drive(client *Client, cwd string) (TurnProof, error) {
	var proof TurnProof
	const session = "demo"
	var receipt struct{ MessageID string }
	var userID string
	client.Notify = func(method string, raw json.RawMessage) {
		if method != "session.event" {
			return
		}
		var notice struct {
			SessionID string
			Event     struct {
				Type string
				Data struct {
					ID     string
					Source struct{ Kind string }
					Reason struct{ Kind string }
				}
			}
		}
		if json.Unmarshal(raw, &notice) != nil || notice.SessionID != session {
			return
		}
		event := notice.Event
		proof.Events = append(proof.Events, event.Type)
		switch event.Type {
		case "user/message":
			if event.Data.Source.Kind == "user" {
				userID = event.Data.ID
			}
		case "turn/end":
			proof.Completed = event.Data.Reason.Kind == "completed"
		}
	}
	if _, err := client.Call("initialize", map[string]string{"cwd": cwd, "provider": "scripted", "model": "fixture"}); err != nil {
		return proof, err
	}
	raw, err := client.Call("session/prompt", map[string]any{"sessionId": session, "contentBlocks": []map[string]string{{"type": "text", "text": "report 3"}}})
	if err != nil {
		return proof, err
	}
	if json.Unmarshal(raw, &receipt) != nil || receipt.MessageID == "" {
		return proof, errors.New("no receipt")
	}
	proof.Accepted = true
	if _, err := client.Call("session/wait", map[string]string{"sessionId": session}); err != nil {
		return proof, err
	}
	proof.Matched = receipt.MessageID == userID
	_, err = client.Call("shutdown", struct{}{})
	return proof, err
}
