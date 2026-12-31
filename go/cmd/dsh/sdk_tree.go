package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/agenttree"
)

func (opts *sdkChildOptions) depthOption(provider string, raw any) bool {
	maxDepth := -1
	if raw != "provider-managed" || provider == "" {
		n, ok := catalogIntegerWithZero(raw, true)
		if !ok || n > 9007199254740991 || int64(int(n)) != n {
			return false
		}
		maxDepth = int(n)
	}
	switch provider {
	case "":
		opts.depth.Shared = &maxDepth
	case "spawn":
		opts.depth.Spawn = &maxDepth
	case "fork":
		opts.depth.Fork = &maxDepth
	default:
		return false
	}
	return true
}

func (s *sdkSession) agentPath() string {
	if s.child != nil {
		return s.child.name
	}
	return agenttree.Lead
}
func (s *sdkSession) agentDepth() int {
	if s.child != nil {
		return strings.Count(s.child.name, "/") + 1
	}
	return 0
}

// The caller holds the root lock until admission commits or fails.
// Only a new activation consumes a slot. Delivery to a live child skips it.
func (s *sdkSession) checkChildSlotLocked() *harness.ToolOutput {
	root := s.lead()
	limit := root.runtime.childOptions.limit
	if root.children.active < limit {
		return nil
	}
	full := subagentFailure("ACTIVATION_LIMIT_REACHED", "subagent limit reached (active child limit: %d); wait for an existing child to finish or complete this work with the current agents", limit)
	return &full
}

func (s *sdkSession) activeSessionLocked(id string) *sdkSession {
	if s.id == id {
		return s
	}
	if member := s.children.find(id); member != nil {
		return member.live
	}
	return nil
}

func (s *sdkSession) orderedMembersLocked() []*sdkChildEntry {
	links := make([]agenttree.Link, len(s.children.catalog))
	for i, e := range s.children.catalog {
		parent := e.owner
		if parent == "" {
			parent = s.id
		}
		links[i] = agenttree.Link{ID: e.ID, Parent: parent}
	}
	result := make([]*sdkChildEntry, 0, len(links))
	for _, index := range agenttree.Order(s.id, links) {
		result = append(result, s.children.catalog[index])
	}
	return result
}

// Visit only children named by committed parent catalogs. Never resume,
// acquire a writer or repair a torn tail just to answer list_agents.
func (s *sdkSession) loadDescendants() {
	if s.child != nil || !s.timeline.native || !s.runtime.childOptions.query {
		return
	}
	seen := map[string]bool{s.id: true}
	for i := 0; i < len(s.children.catalog); i++ {
		member := s.children.catalog[i]
		if member.owner == "" {
			member.owner = s.id
		}
		if seen[member.ID] {
			continue
		}
		seen[member.ID] = true
		if member.Mode != "continuable" {
			if member.Mode == "unknown" {
				member.issue = "unsupported"
			}
			continue
		}
		rows, issue := s.readBranch(member)
		if issue != "" {
			member.issue = issue
			continue
		}
		var direct sdkChildren
		for _, row := range rows[descriptorPosition(rows)+1:] {
			if row.Event.Type == "subagent/catalog" {
				direct.restore(row.Event.Data)
			}
		}
		for _, child := range direct.catalog {
			if seen[child.ID] {
				continue
			}
			child.owner = member.ID
			child.Name = agenttree.ChildPath(member.Name, child.Name)
			s.children.catalog = append(s.children.catalog, child)
		}
	}
}

func (s *sdkSession) readBranch(m *sdkChildEntry) ([]sdkEventRow, string) {
	storage := s.runtime.sessionStorage
	zipped := storage.compression == "zstd"
	if !storage.validID(m.ID) || m.ID == "" || m.CreatedAt <= 0 {
		return nil, "corrupt"
	}
	path, err := findNativeSDKLog(storage.root, m.ID, zipped)
	if err != nil || filepath.Base(path) != nativeSessionFilename(zipped) {
		return nil, "unavailable"
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "unavailable"
	}
	if zipped {
		data, _, _, err = decodeNativeZstd(data)
		if err != nil {
			return nil, "corrupt"
		}
	} else {
		data = data[:bytes.LastIndexByte(data, '\n')+1]
	}
	// A missing generation cannot be queried. A recognizable generation
	// with a broken event stream has a different diagnostic.
	header, _, ok := bytes.Cut(data, []byte{'\n'})
	var h nativeChildHeader
	if !ok || json.Unmarshal(header, &h) != nil || h.Type != "session" || h.ID != m.ID || h.Version != 4 {
		return nil, "unavailable"
	}
	rows, _, err := parseNativeGenerationAtDepth(data, m.ID, 4, m.owner, m.CreatedAt, strings.Count(m.Name, "/")+1)
	if err != nil || descriptorPosition(rows) < 0 {
		return nil, "corrupt"
	}
	return rows, ""
}
