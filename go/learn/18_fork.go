package learn

import "dsh-lesson/harness"

type Missing struct {
	CallID string
	Code   string
}

// ReviewFork reports only synthetic results added by this cut. The parent
// could have progressed since the cut: this is never a queue for retries.
func ReviewFork(input []byte) ([]Missing, error) {
	seed, err := harness.BuildForkSeed(input)
	if err != nil {
		return nil, err
	}
	var missing []Missing
	for _, e := range seed.Events[seed.Inherited:] {
		if e["type"] != "tool/result" {
			continue
		}
		data, _ := e["data"].(map[string]any)
		result, _ := data["message"].(map[string]any)
		failure, _ := data["error"].(map[string]string)
		id, _ := result["toolCallId"].(string)
		if id == "" || failure["code"] == "" {
			return nil, harness.Code("session_corrupt")
		}
		missing = append(missing, Missing{CallID: id, Code: failure["code"]})
	}
	return missing, nil
}
