package main

import (
	"context"

	"dsh-lesson/harness"
	"dsh-lesson/internal/skills"
)

type skillHistory struct {
	loaded, published bool
	visible           *skills.Catalog
}

func (s *sdkSession) restoreCatalogLocked() error {
	if s.skillHistory.loaded {
		return nil
	}
	surface, err := s.readSurfaceLocked()
	if err != nil {
		return err
	}
	history := skillHistory{loaded: true, published: surface.publishedCatalog}
	for _, node := range surface.nodes {
		if node.skillCatalog != nil {
			catalog, ok := skills.ParseCatalog(node.skillCatalog)
			if !ok {
				return harness.Code("session_corrupt")
			}
			history.visible = &catalog
		}
	}
	s.skillHistory = history
	return nil
}

// Only user sources can opt into a skill. Never search generated notices,
// project instructions, tool output or previous user messages for /tokens.
func userSkillBlocks(batch []sdkUserMessage, prompt *sdkUserMessage) []string {
	var blocks []string
	collect := func(msg sdkUserMessage) {
		if msg.Source["kind"] != "user" {
			return
		}
		for _, block := range msg.Content {
			if block.Type == "text" && block.Text != nil {
				blocks = append(blocks, *block.Text)
			}
		}
	}
	for _, msg := range batch {
		collect(msg)
	}
	if prompt != nil {
		collect(*prompt)
	}
	return blocks
}

func (s *sdkSession) skillMessagesLocked(ctx context.Context, cwd string, accepted []sdkUserMessage, prompt *sdkUserMessage) ([]sdkUserMessage, error) {
	registry := s.runtime.skills
	if registry == nil {
		return nil, nil
	}
	if err := s.restoreCatalogLocked(); err != nil {
		return nil, err
	}
	snapshot, err := registry.Snapshot(ctx, cwd)
	if err != nil {
		return nil, err
	}
	var result []sdkUserMessage
	if next := registry.Catalog(snapshot, s.skillHistory.visible, s.skillHistory.published); next != nil {
		message, err := directoryMessage(skills.CatalogKind, next.Text())
		if err != nil {
			return nil, err
		}
		message.Source = next.Fields()
		result = append(result, message)
	}
	for _, name := range skills.Gestures(userSkillBlocks(accepted, prompt)) {
		loaded, code := registry.Load(ctx, snapshot, name, false)
		if code != "" {
			continue
		}
		message, err := directoryMessage(skills.InvocationKind, loaded.Text())
		if err != nil {
			return nil, err
		}
		message.Source["name"] = name
		message.Source["form"] = "instructions"
		result = append(result, message)
	}
	return result, ctx.Err()
}

func (s *sdkSession) rememberCatalogLocked(batch []sdkUserMessage) {
	for _, m := range batch {
		if m.Source["kind"] != skills.CatalogKind {
			continue
		}
		if catalog, ok := skills.ParseCatalog(m.Source); ok {
			s.skillHistory = skillHistory{loaded: true, published: true, visible: &catalog}
		}
	}
}

func (s *sdkSession) skillTool() harness.Tool {
	return s.runtime.skills.Tool(func() string {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.directory.current
	})
}
