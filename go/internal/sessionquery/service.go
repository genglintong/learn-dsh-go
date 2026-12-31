// Package sessionquery reads explicitly selected V4 logs without taking a
// writer lease. The optional SQLite index is derived, never canonical.
package sessionquery

import (
	"context"
	"encoding/json"
	"math"
	"sort"
	"sync"
)

type Object = map[string]any
type Failure string

func (f Failure) Error() string { return "SESSION_QUERY_" + string(f) }

const (
	invalid        Failure = "INVALID_FILTER"
	corrupt        Failure = "CORRUPT_SESSION"
	missing        Failure = "SESSION_NOT_FOUND"
	indexFailure   Failure = "INDEX_FAILED"
	invalidSurface Failure = "INVALID_SURFACE"
)

func object(a any) Object { v, _ := a.(Object); return v }
func array(a any) []any   { v, _ := a.([]any); return v }
func str(a any) string    { v, _ := a.(string); return v }
func finite(v any) (float64, bool) {
	var n float64
	switch value := v.(type) {
	case json.Number:
		var err error
		n, err = value.Float64()
		if err != nil {
			return 0, false
		}
	case int:
		n = float64(value)
	case int64:
		n = float64(value)
	case float64:
		n = value
	default:
		return 0, false
	}
	return n, !math.IsNaN(n) && !math.IsInf(n, 0)
}
func integer(v any) int {
	n, ok := finite(v)
	if !ok || n < 0 || n > 9007199254740991 || float64(int(n)) != n {
		return -1
	}
	return int(n)
}
func copyObject(v Object) Object {
	r := Object{}
	for key, t := range v {
		r[key] = t
	}
	return r
}

type Config struct {
	Root         string
	Index        string
	OpenAt       string
	Compression  string
	Snippet      int
	DefaultLimit int
	MaxLimit     int
	Window       int
}
type Service struct {
	config Config
	live   map[string]*Snapshot
	index  *Index
	mu     sync.Mutex
}

func New(ctx context.Context, c Config) (*Service, error) {
	if c.OpenAt == "" {
		c.OpenAt = "first-search"
	}
	if c.Snippet == 0 {
		c.Snippet = 240
	}
	if c.DefaultLimit == 0 {
		c.DefaultLimit = 20
	}
	if c.MaxLimit == 0 {
		c.MaxLimit = 100
	}
	if c.Window == 0 {
		c.Window = 50
	}
	if c.Index == "" {
		c.Index = ":memory:"
	}
	if (c.OpenAt != "first-search" && c.OpenAt != "startup" && c.OpenAt != "never") || c.Snippet < 1 || c.DefaultLimit < 1 || c.MaxLimit < c.DefaultLimit || c.Window < 1 || c.Compression != "" && c.Compression != "none" && c.Compression != "zstd" {
		return nil, Failure("INVALID_CONFIG")
	}
	s := &Service{config: c, live: map[string]*Snapshot{}}
	if c.OpenAt == "startup" {
		if err := s.ready(ctx); err != nil {
			return nil, err
		}
	}
	return s, nil
}
func (s *Service) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index != nil {
		err := s.index.Close()
		s.index = nil
		return err
	}
	return nil
}
func (s *Service) ready(ctx context.Context) error {
	if s.config.OpenAt == "never" {
		return Failure("SEARCH_DISABLED")
	}
	if s.index == nil {
		idx, err := openIndex(ctx, s.config.Index)
		if err != nil {
			return err
		}
		s.index = idx
	}
	return nil
}

type Snapshot struct {
	committed       int
	path            string
	Header          Object
	Events          []Object
	Live, Persisted bool
	Inherited       int
	Revision        string
	Fold            *Projection
	Err             error
}
type Corpus map[string]*Snapshot

func (e *Snapshot) ID() string { return str(e.Header["id"]) }
func (e *Snapshot) record() Object {
	return Object{"header": e.Header, "live": e.Live, "persisted": e.Persisted, "formatStatus": "current"}
}
func (e *Snapshot) project() (*Projection, error) {
	if e.Err != nil {
		return nil, e.Err
	}
	if e.Fold == nil {
		e.Fold, e.Err = Fold(e.ID(), e.Events)
	}
	return e.Fold, e.Err
}

// Query serializes reconciliation with the next page and with live ownership
// changes. Returned JSON never exposes internal pointers to the caller.
func (s *Service) Query(ctx context.Context, method string, p Object) (out json.RawMessage, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	defer func() {
		if ctx.Err() != nil {
			out = nil
			err = Failure("ABORTED")
		}
	}()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	v, err := s.query(ctx, method, p)
	if err != nil {
		return nil, err
	}
	return json.Marshal(v)
}
func (s *Service) query(ctx context.Context, method string, p Object) (any, error) {
	if method == "publishLive" {
		input, err := json.Marshal(p)
		if err != nil {
			return nil, corrupt
		}
		var owned Object
		if decode(input, &owned) != nil {
			return nil, corrupt
		}
		e, err := fromLive(owned)
		if err != nil {
			return nil, err
		}
		s.live[e.ID()] = e
		return true, nil
	}
	id := str(p["sessionId"])
	if method == "releaseLive" {
		delete(s.live, id)
		return true, nil
	}
	search := method == "searchEvents" || method == "searchSessions"
	if search && s.config.OpenAt == "never" {
		return nil, Failure("SEARCH_DISABLED")
	}
	var batch map[string]bool
	var ids []string
	if method == "readTitleSnapshots" {
		batch = map[string]bool{}
		if array(p["sessionIds"]) == nil {
			return nil, invalid
		}
		for _, v := range array(p["sessionIds"]) {
			id, ok := v.(string)
			if !ok {
				return nil, invalid
			}
			if !batch[id] {
				batch[id] = true
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return []Object{}, nil
		}
	}
	all := batch != nil || search || method == "listSessions" || method == "filterSessions" || method == "traceSession"
	target := ""
	if !all {
		if id == "" {
			return nil, missing
		}
		target = id
	}
	corpus, err := s.read(ctx, target, batch)
	if err != nil {
		return nil, err
	}
	switch method {
	case "searchEvents", "searchSessions":
		return s.search(ctx, corpus, method, p)
	case "readTitleSnapshots":
		rows := make([]Object, 0, len(ids))
		for _, key := range ids {
			e := corpus[key]
			row := Object{"sessionId": key}
			if e == nil || e.Err != nil {
				var cause error = missing
				if e != nil {
					cause = e.Err
				}
				row["status"], row["reason"] = "rejected", Object{"code": cause.Error()}
			} else {
				row["status"], row["value"] = "fulfilled", e.title()
			}
			rows = append(rows, row)
		}
		return rows, nil
	case "listSessions":
		return corpus.list(nil), nil
	case "filterSessions":
		filters, err := filterSet(p["filters"], sessionScope)
		if err != nil {
			return nil, err
		}
		return corpus.list(filters), nil
	case "traceSession":
		return corpus.trace(id)
	}
	e := corpus[id]
	if e == nil {
		return nil, missing
	}
	if e.Err != nil {
		return nil, e.Err
	}
	if method == "readTitle" || method == "readTitleSnapshot" {
		v := e.title()
		if method == "readTitle" {
			return v["title"], nil
		}
		return v, nil
	}
	f, err := e.project()
	if err != nil {
		return nil, err
	}
	v := Object{"session": e.Header, "inheritedEventCount": e.Inherited}
	switch method {
	case "readSession":
		v["events"] = e.Events
	case "listEvents":
		return f.Records, nil
	case "readSurface":
		events := make([]Object, 0, len(f.Nodes))
		for _, i := range f.Nodes {
			events = append(events, e.Events[i])
		}
		v["events"] = events
		v["capturedThroughSeq"] = nil
		if len(e.Events) != 0 {
			v["capturedThroughSeq"] = len(e.Events) - 1
		}
	case "filterEvents":
		filters, err := filterSet(p["filters"], textScope)
		if err != nil {
			return nil, err
		}
		docs := []Object{}
		for _, doc := range f.Documents {
			if filters.match(doc) {
				docs = append(docs, doc)
			}
		}
		return docs, nil
	case "readEvent", "traceEvent":
		seq := integer(p["seq"])
		before, after := 0, 0
		if method == "readEvent" {
			for k, x := range map[string]*int{"before": &before, "after": &after} {
				if raw, ok := p[k]; ok {
					*x = integer(raw)
					if *x < 0 || *x > s.config.Window {
						return nil, Failure("INVALID_WINDOW")
					}
				}
			}
		}
		if seq < 0 || seq >= len(e.Events) {
			return nil, Failure("EVENT_NOT_FOUND")
		}
		if method == "traceEvent" {
			return f.Trace(e.Header, seq), nil
		}
		lo, hi := max(0, seq-before), min(len(e.Events)-1, seq+after)
		v["startSeq"], v["endSeq"], v["target"], v["events"] = lo, hi, e.Events[seq], e.Events[lo:hi+1]
	default:
		return nil, invalid
	}
	return v, nil
}

func (c Corpus) list(filters Filters) []Object {
	rows := make([]Object, 0, len(c))
	for _, e := range c {
		r := e.record()
		if filters.match(r) {
			rows = append(rows, r)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := object(rows[i]["header"]), object(rows[j]["header"])
		if diff := integer(a["createdAt"]) - integer(b["createdAt"]); diff != 0 {
			return diff > 0
		}
		return str(a["id"]) < str(b["id"])
	})
	return rows
}

func (c Corpus) trace(id string) (Object, error) {
	current := c[id]
	if current == nil {
		return nil, missing
	}
	ancestors := []Object{}
	seen := map[string]bool{id: true}
	result := Object{"target": current.record(), "complete": true}
	for {
		parent := str(current.Header["parentSession"])
		if parent == "" {
			result["root"] = current.record()
			break
		}
		if seen[parent] {
			return nil, Failure("INVALID_LINEAGE")
		}
		seen[parent] = true
		current = c[parent]
		if current == nil {
			result["complete"] = false
			result["unresolvedParentId"] = parent
			break
		}
		ancestors = append(ancestors, current.record())
	}
	result["ancestors"] = ancestors
	groups := map[string][]*Snapshot{}
	for _, item := range c {
		parent := str(item.Header["parentSession"])
		groups[parent] = append(groups[parent], item)
	}
	type job struct {
		parent string
		dst    Object
	}
	stack := []job{{id, result}}
	for len(stack) > 0 {
		pos := len(stack) - 1
		item := stack[pos]
		stack = stack[:pos]
		group := groups[item.parent]
		sort.Slice(group, func(i, j int) bool {
			a, b := group[i], group[j]
			if diff := integer(a.Header["createdAt"]) - integer(b.Header["createdAt"]); diff != 0 {
				return diff < 0
			}
			return a.ID() < b.ID()
		})
		nodes := []Object{}
		for _, v := range group {
			row := Object{"session": v.record()}
			nodes = append(nodes, row)
			stack = append(stack, job{v.ID(), row})
		}
		item.dst["descendants"] = nodes
	}
	return result, nil
}

func (e *Snapshot) title() Object {
	v := Object{"session": e.Header}
	for i := len(e.Events) - 1; i >= 0; i-- {
		event := e.Events[i]
		if event["type"] == "session/title" {
			title := copyObject(object(event["data"]))
			title["eventSeq"] = i
			title["updatedAt"] = event["time"]
			v["title"] = title
			break
		}
	}
	return v
}
