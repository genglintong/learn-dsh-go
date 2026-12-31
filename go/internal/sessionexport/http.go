package sessionexport

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"

	"dsh-lesson/internal/sessionquery"
)

const MarkdownPath = "/api/session.markdown"
const ArchivePath = "/api/session.export"

type Selection struct {
	ID          string
	Descendants bool
	Archive     bool
}

func Select(path string, query url.Values) (Selection, bool) {
	id := query.Get("sessionId")
	archive := path == ArchivePath
	if path != MarkdownPath && !archive {
		return Selection{}, false
	}
	descendants := false
	if archive {
		if ids := query["sessionId"]; len(ids) > 0 {
			id = ids[len(ids)-1]
		}
		if flags := query["includeDescendants"]; len(flags) > 0 {
			v := flags[len(flags)-1]
			if v != "true" && v != "false" {
				return Selection{}, false
			}
			descendants = v == "true"
		}
	}
	return Selection{ID: id, Archive: archive, Descendants: descendants}, id != "" && id != "." && id != ".." && !strings.ContainsAny(id, "\\/\x00")
}

func (s Source) Write(ctx context.Context, out io.Writer, item Selection, snap *sessionquery.Snapshot) error {
	if item.Archive {
		return s.WriteZip(ctx, out, snap, item.Descendants)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	path := ""
	if s.IncludePath {
		path = snap.Location()
	}
	_, err := io.WriteString(out, Markdown(snap.Events, path))
	return err
}

// The course listener is local only. Browser page requests are excluded;
// callers must explicitly supply the lesson header. No implicit home lookup.
func (s Source) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	respond := func(status int, message string) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(status)
		if r.Method != "HEAD" {
			_, _ = io.WriteString(w, message)
		}
	}
	if r.Header.Get("X-DSH-Lesson") != "local" || r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		respond(403, "forbidden")
		return
	}
	if r.Method != "GET" && r.Method != "HEAD" {
		w.Header().Set("Allow", "GET, HEAD")
		respond(405, "method not allowed")
		return
	}
	if r.URL.Path != ArchivePath && r.URL.Path != MarkdownPath {
		respond(404, "not found")
		return
	}
	item, ok := Select(r.URL.Path, r.URL.Query())
	if !ok {
		respond(400, "missing or invalid sessionId query parameter")
		return
	}
	snap, err := s.Read(r.Context(), item.ID, item.Archive)
	if err != nil {
		kind := "markdown"
		if item.Archive {
			kind = "log"
		}
		respond(500, "session "+kind+" export failed to read the stored log")
		return
	}
	if snap == nil {
		respond(404, "session not found")
		return
	}
	if item.Archive {
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", "attachment; filename=\""+Filename(item.ID)+"\"")
	} else {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
	}
	w.WriteHeader(200)
	if r.Method == "HEAD" {
		return
	}
	if err := s.Write(r.Context(), w, item, snap); err != nil {
		panic(http.ErrAbortHandler)
	}
}
