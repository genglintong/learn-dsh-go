package harness

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"dsh-lesson/internal/atomicwrite"
)

const maxUploadIndexBytes = 64 << 20

type providerUploadLease struct {
	Scope        string `json:"scope"`
	AttachmentID string `json:"attachmentId"`
	VariantID    string `json:"variantId"`
	FileID       string `json:"fileId"`
	Bytes        int64  `json:"bytes"`
	CreatedAt    int64  `json:"createdAt"`
	ExpiresAt    int64  `json:"expiresAt"`
}

type providerUploadIndex struct {
	home  string
	path  string
	scope string
}

func newProviderUploadIndex(home, endpoint, key string) providerUploadIndex {
	return uploadIndexFor(home, endpoint, "x-api-key", key)
}
func uploadIndexFor(home, endpoint, header, key string) providerUploadIndex {
	// Match JSON.stringify of the sorted auth header entries without persisting the key.
	escaped := strings.NewReplacer(`\\`, `\\`, `\u2028`, "\u2028", `\u2029`, "\u2029").Replace(wireImageQuote(key))
	hash := sha256.Sum256([]byte(endpoint + "\x00" + `[[` + wireImageQuote(header) + `,` + escaped + `]]`))
	return providerUploadIndex{home: home, path: filepath.Join(home, "llm-deepseek", "files-v3.json"), scope: hex.EncodeToString(hash[:])}
}

func (lease *providerUploadLease) UnmarshalJSON(data []byte) error {
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	for name, field := range map[string]*string{"scope": &lease.Scope, "attachmentId": &lease.AttachmentID,
		"variantId": &lease.VariantID, "fileId": &lease.FileID} {
		if json.Unmarshal(wire[name], field) != nil || *field == "" {
			return Code("files_api")
		}
	}
	for name, field := range map[string]*int64{"bytes": &lease.Bytes, "createdAt": &lease.CreatedAt, "expiresAt": &lease.ExpiresAt} {
		var number *float64
		if json.Unmarshal(wire[name], &number) != nil || number == nil ||
			*number < 0 || *number > 1<<53-1 || math.Trunc(*number) != *number {
			return Code("files_api")
		}
		*field = int64(*number)
	}
	if !imageIDPattern.MatchString("sha256:"+lease.Scope) ||
		!imageIDPattern.MatchString(lease.AttachmentID) || !imageIDPattern.MatchString(lease.VariantID) {
		return Code("files_api")
	}
	return nil
}

type uploadIndexDocument struct {
	Version int                   `json:"formatVersion"`
	Records []providerUploadLease `json:"records"`
}

func (idx providerUploadIndex) load() ([]providerUploadLease, error) {
	info, err := os.Lstat(idx.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxUploadIndexBytes {
		return nil, Code("files_api")
	}
	file, err := os.Open(idx.path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() {
		return nil, Code("files_api")
	}
	data, err := io.ReadAll(io.LimitReader(file, maxUploadIndexBytes+1))
	if err != nil || len(data) > maxUploadIndexBytes {
		return nil, Code("files_api")
	}
	var wire map[string]json.RawMessage
	var version float64
	var records []providerUploadLease
	if json.Unmarshal(data, &wire) != nil || json.Unmarshal(wire["formatVersion"], &version) != nil || version != 3 ||
		json.Unmarshal(wire["records"], &records) != nil {
		return nil, nil
	}
	keys := make(map[[2]string]bool, len(records))
	for _, record := range records {
		key := [2]string{record.Scope, record.VariantID}
		if keys[key] {
			return nil, nil
		}
		keys[key] = true
	}
	return records, nil
}

func (idx providerUploadIndex) find(leases []providerUploadLease, variant string, now int64) providerUploadLease {
	for _, lease := range leases {
		if lease.Scope == idx.scope && lease.VariantID == variant && lease.ExpiresAt-now > fileRefreshMargin*1000 {
			return lease
		}
	}
	return providerUploadLease{}
}

func (idx providerUploadIndex) get(variant string) (providerUploadLease, error) {
	leases, err := idx.load()
	return idx.find(leases, variant, time.Now().UnixMilli()), err
}

func (idx providerUploadIndex) commit(ctx context.Context, candidate providerUploadLease, consumeLegacy func() error) (providerUploadLease, error) {
	release, err := acquireUploadIndexLock(ctx, idx.path)
	if err != nil {
		return providerUploadLease{}, err
	}
	defer release()
	leases, err := idx.load()
	if err != nil {
		return providerUploadLease{}, err
	}
	if consumeLegacy != nil {
		// Consume the old cache entry before publishing it. A crash may lose a
		// cache hit, but a later invalidation can never resurrect this generation.
		if err := consumeLegacy(); err != nil {
			return providerUploadLease{}, err
		}
	}
	now := time.Now().UnixMilli()
	if existing := idx.find(leases, candidate.VariantID, now); existing.FileID != "" {
		return existing, nil
	}
	leases = slices.DeleteFunc(leases, func(lease providerUploadLease) bool {
		return lease.ExpiresAt-now <= fileRefreshMargin*1000 || lease.Scope == idx.scope && lease.VariantID == candidate.VariantID
	})
	leases = append(leases, candidate)
	return candidate, writeProviderFile(idx.path, uploadIndexDocument{Version: 3, Records: leases})
}

func (idx providerUploadIndex) remove(ctx context.Context, generations map[string]string) error {
	release, err := acquireUploadIndexLock(ctx, idx.path)
	if err != nil {
		return err
	}
	defer release()
	leases, err := idx.load()
	if err != nil {
		return err
	}
	before := len(leases)
	leases = slices.DeleteFunc(leases, func(lease providerUploadLease) bool {
		return lease.Scope == idx.scope && generations[lease.VariantID] == lease.FileID
	})
	if len(leases) == before {
		return nil
	}
	return writeProviderFile(idx.path, uploadIndexDocument{Version: 3, Records: leases})
}

func acquireUploadIndexLock(ctx context.Context, indexPath string) (func(), error) {
	return atomicwrite.Acquire(ctx, indexPath)
}
