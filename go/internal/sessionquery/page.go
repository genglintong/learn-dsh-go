package sessionquery

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
)

// The instance key is generated in openIndex. Bind the normalized request
// without copying a session name or a search string into a reusable cursor.
func (idx *Index) signed(key string, v uint64, offset int) []byte {
	body := binary.BigEndian.AppendUint64(nil, v)
	body = binary.BigEndian.AppendUint64(body, uint64(offset))
	mac := hmac.New(sha256.New, idx.secret[:])
	mac.Write([]byte(key))
	mac.Write(body)
	return mac.Sum(body)
}
func (idx *Index) cursor(key string, v uint64, offset int) string {
	return base64.RawURLEncoding.EncodeToString(idx.signed(key, v, offset))
}

func (idx *Index) pageOffset(value, key string, current uint64) (int, error) {
	invalidPage := Failure("INVALID_CURSOR")
	if len(value) != 64 {
		return 0, invalidPage
	}
	decoded, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(decoded) != 48 {
		return 0, invalidPage
	}
	version := binary.BigEndian.Uint64(decoded)
	offset := int(binary.BigEndian.Uint64(decoded[8:]))
	if offset < 0 || !hmac.Equal(idx.signed(key, version, offset), decoded) {
		return 0, invalidPage
	}
	if version != current {
		return 0, Failure("STALE_CURSOR")
	}
	return offset, nil
}
