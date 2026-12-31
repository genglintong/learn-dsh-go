package sessionquery

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/binary"
	"encoding/json"
	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// The teaching index has its own application id. Refuse upstream, canonical
// and foreign data before starting SQLite. Never reset an unfamiliar file.
const applicationID = 0x44534C51

type Index struct {
	db      *sql.DB
	secret  [32]byte
	epoch   uint64
	state   map[string]string
	version map[string]uint64
}

func indexDirectory(path string) bool {
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		parent := filepath.Dir(path)
		return parent != path && indexDirectory(parent) && os.Mkdir(path, 0700) == nil
	}
	if err != nil || !info.IsDir() {
		return false
	}
	canonical, err := filepath.EvalSymlinks(path)
	return err == nil && canonical == path
}
func claimIndex(path string) error {
	if path == ":memory:" {
		return nil
	}
	ext := filepath.Ext(path)
	if ext != ".db" && ext != ".sqlite" && ext != ".sqlite3" {
		return indexFailure
	}
	absolute, err := filepath.Abs(path)
	if err != nil || !indexDirectory(filepath.Dir(absolute)) {
		return indexFailure
	}
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		info, statErr := os.Lstat(path + suffix)
		if !os.IsNotExist(statErr) && (statErr != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0) {
			return indexFailure
		}
	}
	if f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600); err == nil {
		return f.Close()
	} else if !os.IsExist(err) {
		return indexFailure
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		return indexFailure
	}
	if info.Size() == 0 {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return indexFailure
	}
	defer f.Close()
	var buf [72]byte
	if _, err := io.ReadFull(f, buf[:]); err != nil || string(buf[:16]) != "SQLite format 3\x00" || binary.BigEndian.Uint32(buf[68:]) != applicationID || binary.BigEndian.Uint32(buf[60:]) != 1 {
		return indexFailure
	}
	return nil
}
func openIndex(ctx context.Context, path string) (*Index, error) {
	if claimIndex(path) != nil {
		return nil, indexFailure
	}
	if path != ":memory:" {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, indexFailure
		}
		path = (&url.URL{Scheme: "file", Path: filepath.ToSlash(absolute)}).String()
	}
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, indexFailure
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	// Live docs always use an in-memory temp table, even for a durable index.
	schema := []string{
		"PRAGMA trusted_schema=OFF", "PRAGMA temp_store=MEMORY", "PRAGMA secure_delete=ON", "PRAGMA busy_timeout=1200",
		"PRAGMA application_id=1146309713", "PRAGMA user_version=1",
		"CREATE TABLE IF NOT EXISTS source(id TEXT PRIMARY KEY, revision TEXT NOT NULL) STRICT",
		"CREATE VIRTUAL TABLE IF NOT EXISTS docs USING fts5(text, sid UNINDEXED, seq UNINDEXED, size UNINDEXED, tokenize='unicode61')",
		"CREATE VIRTUAL TABLE temp.resident USING fts5(text, sid UNINDEXED, seq UNINDEXED, size UNINDEXED, tokenize='unicode61')",
	}
	for _, stmt := range schema {
		if _, err = db.ExecContext(ctx, stmt); err != nil {
			db.Close()
			return nil, indexFailure
		}
	}
	idx := &Index{db: db, state: map[string]string{}, version: map[string]uint64{}}
	rand.Read(idx.secret[:])
	return idx, nil
}
func (idx *Index) Close() error { return idx.db.Close() }
func (idx *Index) reconcile(ctx context.Context, c Corpus) error {
	tx, err := idx.db.BeginTx(ctx, nil)
	if err != nil {
		return indexFailure
	}
	defer tx.Rollback()
	stored := map[string]string{}
	rows, err := tx.QueryContext(ctx, "SELECT id,revision FROM source")
	if err != nil {
		return indexFailure
	}
	for rows.Next() {
		var id, rev string
		if rows.Scan(&id, &rev) != nil {
			rows.Close()
			return indexFailure
		}
		stored[id] = rev
	}
	rows.Close()
	if rows.Err() != nil {
		return indexFailure
	}
	exec := func(query string, args ...any) bool { _, err := tx.ExecContext(ctx, query, args...); return err == nil }
	if !exec("DELETE FROM resident") {
		return indexFailure
	}
	for id, rev := range stored {
		if e := c[id]; e == nil || !e.Persisted || !e.Live && e.Revision != rev {
			if !exec("DELETE FROM docs WHERE sid=?", id) || !exec("DELETE FROM source WHERE id=?", id) {
				return indexFailure
			}
			delete(stored, id)
		}
	}
	state := map[string]string{}
	for id, e := range c {
		data, _ := json.Marshal([]any{e.Revision, e.Live, e.Persisted})
		state[id] = digest(data)
		if !e.Live && stored[id] == e.Revision {
			continue
		}
		if e.Err != nil {
			return Failure("PERSISTENCE_FAILED")
		}
		f, err := e.project()
		if err != nil {
			return err
		}
		table := "docs"
		if e.Live {
			table = "resident"
		} else if !exec("INSERT INTO source VALUES(?,?)", id, e.Revision) {
			return indexFailure
		}
		for _, doc := range f.Documents {
			text := sanitize(str(doc["text"]))
			if !exec("INSERT INTO "+table+"(text,sid,seq,size) VALUES(?,?,?,?)", text, id, integer(doc["seq"]), utf8.RuneCountInString(text)) {
				return indexFailure
			}
		}
	}
	if tx.Commit() != nil {
		return indexFailure
	}
	for id, v := range state {
		if idx.state[id] != v {
			idx.epoch++
			idx.version[id] = idx.epoch
		}
	}
	for id := range idx.state {
		if _, ok := state[id]; !ok {
			idx.epoch++
			delete(idx.version, id)
		}
	}
	idx.state = state
	return nil
}

type candidate struct {
	id                     string
	seq, score, size, time int
	hit                    Object
}

func (idx *Index) find(ctx context.Context, c Corpus, r request, snippet int) ([]candidate, error) {
	var hits []candidate
	for _, table := range []string{"docs", "resident"} {
		sql := "SELECT sid, seq, size, highlight(" + table + ",0,?,?) FROM " + table + " WHERE " + table + " MATCH ?"
		rows, err := idx.db.QueryContext(ctx, sql, startMark, endMark, Quote(r.term))
		if err != nil {
			return nil, indexFailure
		}
		for rows.Next() {
			var id, marked string
			var seq, size int
			if rows.Scan(&id, &seq, &size, &marked) != nil {
				rows.Close()
				return nil, indexFailure
			}
			e := c[id]
			if e == nil || e.Live != (table == "resident") || r.within && r.id != id || !r.sessions.match(e.record()) {
				continue
			}
			view, err := e.project()
			if err != nil || seq < 0 || seq >= len(view.Records) {
				rows.Close()
				return nil, indexFailure
			}
			record := view.Records[seq]
			if !r.events.match(record) {
				continue
			}
			hit := copyObject(record)
			hit["snippet"] = Snippet(marked, snippet)
			hits = append(hits, candidate{id, seq, strings.Count(marked, startMark), size, integer(hit["time"]), hit})
		}
		rows.Close()
		if rows.Err() != nil {
			return nil, indexFailure
		}
	}
	return hits, nil
}
