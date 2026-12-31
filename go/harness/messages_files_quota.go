package harness

import (
	"cmp"
	"context"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
)

var fileQuotaError = regexp.MustCompile(`(?i)quota|storage|stored files|file count|too many files`)

type quotaReservation struct {
	done      chan struct{}
	available int
}

type fileQuotaRecovery struct {
	batch int
	mu    sync.Mutex
	tail  *quotaReservation
}

func (d *messagesDeepSeek) reserveQuotaSlot(ctx context.Context) bool {
	recovery := d.fileQuota
	if recovery == nil {
		return false
	}
	next := &quotaReservation{done: make(chan struct{})}
	recovery.mu.Lock()
	previous := recovery.tail
	recovery.tail = next
	recovery.mu.Unlock()
	defer func() {
		recovery.mu.Lock()
		defer recovery.mu.Unlock()
		close(next.done)
		if recovery.tail == next {
			recovery.tail = nil
		}
	}()
	if previous != nil {
		<-previous.done
		next.available = previous.available
	}
	if ctx.Err() != nil {
		return false
	}
	if next.available == 0 {
		next.available = d.reclaimOldestOwned(ctx, recovery.batch)
	}
	if next.available == 0 {
		return false
	}
	next.available--
	return true
}

func (d *messagesDeepSeek) filesJSON(ctx context.Context, method, path string, limit int64, output any) bool {
	response, err := d.requestFile(ctx, method, path, nil, "")
	if err != nil {
		return false
	}
	defer response.Body.Close()
	return response.StatusCode >= 200 && response.StatusCode < 300 && decodeFilesJSON(response.Body, limit, output) == nil
}

func (d *messagesDeepSeek) reclaimOldestOwned(ctx context.Context, limit int) int {
	type candidate struct {
		id      string
		created int64
	}
	var oldest []candidate
	seen := make(map[string]bool)
	cursors := make(map[string]bool)
	after := ""
	for {
		query := url.Values{"limit": {"1000"}}
		if after != "" {
			query.Set("after_id", after)
		}
		var page struct {
			Data    []providerFileWire `json:"data"`
			More    *bool              `json:"has_more"`
			FirstID *string            `json:"first_id"`
			LastID  *string            `json:"last_id"`
		}
		if !d.filesJSON(ctx, http.MethodGet, "/files?"+query.Encode(), 16<<20, &page) || page.Data == nil || page.More == nil {
			return 0
		}
		for _, file := range page.Data {
			created, valid := file.creationTime()
			if !valid {
				return 0
			}
			if !strings.HasPrefix(file.Filename, "dsh-") || seen[file.ID] {
				continue
			}
			seen[file.ID] = true
			oldest = append(oldest, candidate{file.ID, created})
		}
		slices.SortStableFunc(oldest, func(a, b candidate) int { return cmp.Compare(a.created, b.created) })
		oldest = oldest[:min(limit, len(oldest))]
		if !*page.More || page.LastID == nil || *page.LastID == "" || len(*page.LastID) > 4096 || cursors[*page.LastID] {
			break
		}
		after = *page.LastID
		cursors[after] = true
	}
	// A file returned as a cursor must remain available until pagination ends.
	for _, file := range oldest {
		if !d.deleteProviderFile(ctx, file.id) {
			return 0
		}
	}
	return len(oldest)
}

func (d *messagesDeepSeek) deleteProviderFile(ctx context.Context, id string) bool {
	var deleted struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	}
	return id != "." && id != ".." &&
		d.filesJSON(ctx, http.MethodDelete, "/files/"+url.PathEscape(id), 64<<10, &deleted) &&
		deleted.ID == id && deleted.Type == "file_deleted"
}
