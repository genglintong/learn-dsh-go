package harness

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"dsh-lesson/internal/filelock"
)

const (
	messagesFilesBeta = "files-api-2025-04-14"
	fileTTLSeconds    = 7 * 24 * 60 * 60
	fileRefreshMargin = 60 * 60
	fileUploadTimeout = 20 * time.Second
)

type requestImage struct {
	ref        ImageRef
	key        string
	version    imageVersion
	data       []byte
	sourcePath string
}

type imageVersion struct {
	ImageSize
	MediaType string
	Bytes     int
}

type preparedImages struct {
	unique        []requestImage
	byID          map[string]requestImage
	inlineLengths []int
}

func (d *messagesDeepSeek) prepareImages(ctx context.Context, messages []Message) (preparedImages, error) {
	images := preparedImages{}
	if d.imagePolicy == nil {
		return images, nil
	}
	images.byID = make(map[string]requestImage)
	var refs []ImageRef
	for _, message := range messages {
		ordinal := 0
		for _, block := range message.InputBlocks() {
			if block.Type != "image" {
				continue
			}
			if (message.Role != "user" && message.Role != "tool") || block.Attachment == nil || !block.Attachment.Valid() {
				return preparedImages{}, Code("invalid_attachment_ref")
			}
			if _, offloaded := slices.BinarySearch(message.OffloadedImages, ordinal); !offloaded {
				refs = append(refs, *block.Attachment)
			}
			ordinal++
		}
	}
	for _, ref := range refs {
		if existing, loaded := images.byID[ref.ID]; loaded {
			if existing.ref.ImageSize != ref.ImageSize || existing.ref.MediaType != ref.MediaType || existing.ref.Bytes != ref.Bytes {
				return preparedImages{}, Code("attachment_corrupt")
			}
			continue
		}
		if ctx.Err() != nil {
			return preparedImages{}, Code("provider_transport")
		}
		item, err := d.images.readRequestImage(ctx, ref, *d.imagePolicy)
		if err != nil {
			return preparedImages{}, err
		}
		images.byID[ref.ID] = item
		images.unique = append(images.unique, item)
	}
	lengths := make([]int, 0, len(refs))
	for _, ref := range refs {
		bytes := images.byID[ref.ID].version.Bytes
		lengths = append(lengths, bytes)
		images.inlineLengths = append(images.inlineLengths, base64.StdEncoding.EncodedLen(bytes))
	}
	if err := d.imageBudget.required(lengths, false); err != nil {
		return preparedImages{}, err
	}
	return images, nil
}

type providerFileRecord struct {
	FileID    string `json:"fileId"`
	ExpiresAt int64  `json:"expiresAt"`
}

func fileIndexEntry(root, scope, key string, create bool) (string, error) {
	path := root
	if create {
		if err := os.MkdirAll(path, 0700); err != nil {
			return "", err
		}
	}
	for _, part := range []string{".attachments", "v1", "deepseek-files", scope} {
		path = filepath.Join(path, part)
		if create {
			if err := os.Mkdir(path, 0700); err == nil {
				if err := syncFileIndexDirectory(path); err != nil {
					return "", err
				}
			} else if !errors.Is(err, os.ErrExist) {
				return "", err
			}
		}
		entry, err := os.Lstat(path)
		if err != nil || !entry.IsDir() {
			return "", Code("attachment_io")
		}
	}
	return filepath.Join(path, key+".json"), nil
}

func waitFileRequest(ctx context.Context, interval time.Duration) error {
	timer := time.NewTimer(interval)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func readProviderFile(path string) providerFileRecord {
	var record providerFileRecord
	entry, err := os.Lstat(path)
	if err != nil || !entry.Mode().IsRegular() || entry.Size() > 16<<10 {
		return record
	}
	file, err := os.Open(path)
	if err != nil {
		return record
	}
	defer file.Close()
	current, err := file.Stat()
	if err != nil || !os.SameFile(entry, current) {
		return record
	}
	if decodeFilesJSON(file, 16<<10, &record) != nil || len(record.FileID) > 4096 {
		return providerFileRecord{}
	}
	return record
}

func syncFileIndexDirectory(path string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	dir, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func writeProviderFile(path string, record any) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	writeErr := json.NewEncoder(tmp).Encode(record)
	syncErr := tmp.Sync()
	closeErr := tmp.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	return syncFileIndexDirectory(path)
}

func (d *messagesDeepSeek) ensureProviderFile(ctx context.Context, image requestImage) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, fileUploadTimeout)
	defer cancel()
	index := d.uploadIndex
	variant := "sha256:" + image.key
	if record, err := index.get(variant); err != nil || record.FileID != "" {
		return record.FileID, err
	}
	path, err := fileIndexEntry(index.home, index.scope, image.key, true)
	if err != nil {
		return "", err
	}
	lock, err := filelock.Wait(ctx, path+".lock")
	if err != nil {
		return "", err
	}
	defer lock.Close()
	if record, err := index.get(variant); err != nil || record.FileID != "" {
		return record.FileID, err
	}
	if migrated, err := d.migrateProviderFile(ctx, image); err != nil || migrated != "" {
		return migrated, err
	}
	record, err := d.uploadProviderFile(ctx, image)
	if err != nil {
		return "", err
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	selected, err := index.commit(ctx, d.providerLease(image, record), nil)
	if err == nil && selected.FileID != record.FileID {
		// Another process committed during the upload. Only the unreferenced
		// file created by this operation is eligible for best-effort cleanup.
		_ = d.deleteProviderFile(ctx, record.FileID)
	}
	return selected.FileID, err
}

func (d *messagesDeepSeek) providerLease(image requestImage, record providerFileRecord) providerUploadLease {
	return providerUploadLease{Scope: d.uploadIndex.scope, AttachmentID: image.ref.ID, VariantID: "sha256:" + image.key,
		FileID: record.FileID, Bytes: int64(image.version.Bytes), CreatedAt: (record.ExpiresAt - fileTTLSeconds) * 1000,
		ExpiresAt: record.ExpiresAt * 1000}
}

func (d *messagesDeepSeek) migrateProviderFile(ctx context.Context, image requestImage) (string, error) {
	if d.authHeader != "x-api-key" {
		return "", nil
	}
	endpoint := strings.TrimSuffix(d.endpoint, "/messages")
	oldHash := sha256.Sum256([]byte(endpoint + "\x00" + d.key))
	path, err := fileIndexEntry(d.images.Root, hex.EncodeToString(oldHash[:]), image.key, false)
	if err != nil || readProviderFile(path).FileID == "" {
		return "", nil
	}
	lock, err := filelock.Wait(ctx, path+".lock")
	if err != nil {
		return "", err
	}
	defer lock.Close()
	record := readProviderFile(path)
	if record.FileID == "" || record.ExpiresAt <= time.Now().Unix()+fileRefreshMargin ||
		record.ExpiresAt < fileTTLSeconds || record.ExpiresAt > (1<<53-1)/1000 {
		return "", nil
	}
	selected, err := d.uploadIndex.commit(ctx, d.providerLease(image, record), func() error {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return syncFileIndexDirectory(path)
	})
	return selected.FileID, err
}

func (d *messagesDeepSeek) uploadProviderFile(ctx context.Context, image requestImage) (providerFileRecord, error) {
	failure := Code("files_api")
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	if err := form.WriteField("expires_after[anchor]", "created_at"); err != nil {
		return providerFileRecord{}, failure
	}
	if err := form.WriteField("expires_after[seconds]", strconv.Itoa(fileTTLSeconds)); err != nil {
		return providerFileRecord{}, failure
	}
	hash := strings.TrimPrefix(image.ref.ID, "sha256:")
	filename := "dsh-" + hash[:16] + "-" + image.key[:8] + "." + strings.TrimPrefix(image.version.MediaType, "image/")
	part, err := form.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {fmt.Sprintf(`form-data; name="file"; filename=%q`, filename)},
		"Content-Type":        {image.version.MediaType},
	})
	if err != nil {
		return providerFileRecord{}, failure
	}
	if _, err := part.Write(image.data); err != nil || form.Close() != nil {
		return providerFileRecord{}, failure
	}

	reclaimed := false
	for attempt := 0; ; attempt++ {
		resp, err := d.requestFile(ctx, http.MethodPost, "/files", bytes.NewReader(body.Bytes()), form.FormDataContentType())
		if err != nil {
			return providerFileRecord{}, failure
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			record := parseProviderFile(resp.Body, image.version.Bytes)
			resp.Body.Close()
			if record.FileID != "" {
				return record, nil
			}
			return providerFileRecord{}, failure
		}
		detail := readMessagesProviderError(resp.Body).detail()
		resp.Body.Close()
		if attempt == 2 {
			return providerFileRecord{}, failure
		}
		if fileQuotaError.MatchString(detail) {
			if reclaimed || !d.reserveQuotaSlot(ctx) {
				return providerFileRecord{}, failure
			}
			reclaimed = true
			continue
		}
		if resp.StatusCode != http.StatusTooManyRequests {
			return providerFileRecord{}, failure
		}
		interval := max(500*time.Millisecond, filesRetryAfter(resp.Header.Get("Retry-After")))
		if deadline, _ := ctx.Deadline(); time.Until(deadline) <= interval || waitFileRequest(ctx, interval) != nil {
			return providerFileRecord{}, failure
		}
	}
}

func (d *messagesDeepSeek) requestFile(ctx context.Context, method, path string, body io.Reader, contentType string) (*http.Response, error) {
	endpoint := strings.TrimSuffix(d.endpoint, "/messages") + path
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set(d.authHeader, d.key)
	req.Header.Set("Anthropic-Version", "2023-06-01")
	req.Header.Set("Anthropic-Beta", messagesFilesBeta)
	return d.client.Do(req)
}

func filesRetryAfter(value string) time.Duration {
	if seconds, err := strconv.ParseUint(value, 10, 32); err == nil {
		return time.Duration(seconds) * time.Second
	}
	if until, err := http.ParseTime(value); err == nil {
		return time.Until(until)
	}
	return 0
}

type providerFileWire struct {
	ID        string  `json:"id"`
	Type      string  `json:"type"`
	Filename  string  `json:"filename"`
	MIMEType  *string `json:"mime_type"`
	Size      *int64  `json:"size_bytes"`
	CreatedAt string  `json:"created_at"`
}

func (wire providerFileWire) creationTime() (int64, bool) {
	if wire.ID == "" || len(wire.ID) > 4096 || wire.Type != "file" || wire.Filename == "" ||
		wire.MIMEType == nil || wire.Size == nil || *wire.Size < 0 || *wire.Size > 1<<53-1 {
		return 0, false
	}
	created, err := time.Parse(time.RFC3339, wire.CreatedAt)
	return created.Unix(), err == nil && created.Unix() >= 0
}

func parseProviderFile(body io.Reader, expectedBytes int) providerFileRecord {
	var wire providerFileWire
	if decodeFilesJSON(body, 64<<10, &wire) != nil {
		return providerFileRecord{}
	}
	created, valid := wire.creationTime()
	if !valid || *wire.Size != int64(expectedBytes) {
		return providerFileRecord{}
	}
	return providerFileRecord{FileID: wire.ID, ExpiresAt: created + fileTTLSeconds}
}

func decodeFilesJSON(body io.Reader, limit int64, output any) error {
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil || int64(len(data)) > limit {
		return Code("files_api")
	}
	return json.Unmarshal(data, output)
}

// resolveProviderFiles returns nil when the complete request must use inline image data.
func (d *messagesDeepSeek) resolveProviderFiles(ctx context.Context, images []requestImage) map[string]string {
	if len(images) == 0 {
		return nil
	}
	batch, abort := context.WithCancel(ctx)
	defer abort()
	queue := make(chan requestImage, len(images))
	for _, image := range images {
		queue <- image
	}
	close(queue)
	ids := make(map[string]string, len(images))
	var results sync.Mutex
	var workers sync.WaitGroup
	for worker := 0; worker < min(3, len(images)); worker++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for image := range queue {
				if batch.Err() != nil {
					return
				}
				id, err := d.ensureProviderFile(batch, image)
				if err != nil {
					abort()
					return
				}
				results.Lock()
				ids[image.ref.ID] = id
				results.Unlock()
			}
		}()
	}
	workers.Wait()
	if batch.Err() != nil {
		return nil
	}
	return ids
}

var (
	fileMention = regexp.MustCompile(`(?i)\bfile(?:[_ -]?(?:id|api|not[_ -]?found|deleted|expired))?`)
	fileMissing = regexp.MustCompile(`(?i)expired|not[_ -]?found|deleted|do(?:es)? not exist|not created under (?:this|your) account`)
	fileInvalid = regexp.MustCompile(`(?i)invalid.{0,20}file[_ -]?(?:id|api)|file[_ -]?(?:id|api).{0,20}invalid`)
)

func readMessagesProviderError(body io.Reader) messagesErrorFields {
	var wire struct {
		Error messagesErrorFields `json:"error"`
	}
	if decodeFilesJSON(body, 1<<20, &wire) != nil {
		return messagesErrorFields{}
	}
	return wire.Error
}

func containsProviderFileID(detail, id string) bool {
	word := func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) || r == '_' || r == '-' }
	for start := 0; start < len(detail); {
		position := strings.Index(detail[start:], id)
		if position < 0 {
			return false
		}
		offset := start + position
		left, _ := utf8.DecodeLastRuneInString(detail[:offset])
		right, _ := utf8.DecodeRuneInString(detail[offset+len(id):])
		if !word(left) && !word(right) {
			return true
		}
		start = offset + 1
	}
	return false
}

func (d *messagesDeepSeek) invalidateStaleFiles(ctx context.Context, files map[string]string, images map[string]requestImage, detail string) (bool, error) {
	if len(files) == 0 || !fileMention.MatchString(detail) || !(fileMissing.MatchString(detail) || fileInvalid.MatchString(detail)) {
		return false, nil
	}
	containsID := false
	for _, fileID := range files {
		containsID = containsID || containsProviderFileID(detail, fileID)
	}
	generations := make(map[string]string)
	for attachmentID, fileID := range files {
		if containsID && !containsProviderFileID(detail, fileID) {
			continue
		}
		generations["sha256:"+images[attachmentID].key] = fileID
	}
	err := d.uploadIndex.remove(ctx, generations)
	return err == nil, err
}
