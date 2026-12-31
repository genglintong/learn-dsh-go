package learn

import (
	"encoding/base64"
	"encoding/json"
)

type DeskKey struct {
	Created int64
	ID      string
}

func (k DeskKey) Encode() string {
	b, _ := json.Marshal([]any{k.Created, k.ID})
	return base64.RawURLEncoding.EncodeToString(b)
}

func ReadDeskKey(token string) (DeskKey, bool) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	var fields []json.RawMessage
	if err != nil || json.Unmarshal(raw, &fields) != nil || len(fields) != 2 {
		return DeskKey{}, false
	}
	var k DeskKey
	if json.Unmarshal(fields[0], &k.Created) != nil || json.Unmarshal(fields[1], &k.ID) != nil {
		return DeskKey{}, false
	}
	if k.Created < 0 || k.Created > (1<<53)-1 || k.ID == "" {
		return DeskKey{}, false
	}
	return k, k.Encode() == token
}
