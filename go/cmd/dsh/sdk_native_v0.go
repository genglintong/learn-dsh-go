package main

import (
	"encoding/json"
	"strconv"

	"dsh-lesson/harness"
)

func normalizeNativeV0(kind string, dataRaw json.RawMessage, id string, seq int) (json.RawMessage, error) {
	bad := harness.Code("session_corrupt")
	var data nativeV3Object
	if json.Unmarshal(dataRaw, &data) != nil || data == nil {
		return nil, bad
	}
	switch kind {
	case "turn/start":
		if data["trigger"] == nil {
			return dataRaw, nil
		}
		var trigger nativeV3Object
		if len(data) != 2 || data["turn"] == nil || json.Unmarshal(data["trigger"], &trigger) != nil ||
			nativeV3String(trigger["kind"]) == "" {
			return nil, bad
		}
		delete(data, "trigger")
	case "request/header":
		if nativeV3String(data["reason"]) == "fallback" {
			return nil, harness.Code("session_format_unsupported")
		}
		var header nativeV3Object
		if json.Unmarshal(data["header"], &header) != nil || header == nil {
			return nil, bad
		}
		if header["messagePrefix"] == nil {
			return dataRaw, nil
		}
		var prefix []json.RawMessage
		if json.Unmarshal(header["messagePrefix"], &prefix) != nil || prefix == nil {
			return nil, bad
		}
		delete(header, "messagePrefix")
		data["header"], _ = json.Marshal(header)
	case "user/message":
		if data["id"] != nil || data["role"] != nil || data["message"] != nil ||
			data["content"] == nil || data["source"] == nil {
			return dataRaw, nil
		}
		data["id"], _ = json.Marshal("legacy-message:" + id + ":" + strconv.Itoa(seq))
		data["role"] = json.RawMessage(`"user"`)
	case "assistant/message":
		if data["message"] != nil || data["content"] == nil || data["provenance"] == nil {
			return dataRaw, nil
		}
		var source nativeV3Object
		if json.Unmarshal(data["provenance"], &source) != nil || source == nil {
			return nil, bad
		}
		source["kind"] = json.RawMessage(`"model"`)
		messageID, _ := json.Marshal("legacy-message:" + id + ":" + strconv.Itoa(seq))
		producer, _ := json.Marshal(source)
		data["message"], _ = json.Marshal(nativeV3Object{"id": messageID, "role": json.RawMessage(`"assistant"`),
			"content": data["content"], "source": producer})
		delete(data, "content")
		delete(data, "provenance")
	default:
		return dataRaw, nil
	}
	return json.Marshal(data)
}
