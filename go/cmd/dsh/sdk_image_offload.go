package main

import (
	"bytes"
	"encoding/json"
	"strconv"

	"dsh-lesson/harness"
)

type sdkOffloadTarget struct {
	Seq     int   `json:"seq"`
	Indexes []int `json:"imageIndexes"`
}

func hasImageOffload(rows []sdkEventRow) bool {
	for _, row := range rows {
		for _, event := range row.events() {
			if event.Type == "image/offload" {
				return true
			}
		}
	}
	return false
}

func (surface *sdkSurface) applyImageOffload(event sdkEvent) error {
	corrupt := harness.Code("session_corrupt")
	if event.SurfaceOp != nil || len(event.SourceEventSeqs) != 0 {
		return corrupt
	}
	var data struct {
		Targets []struct {
			Seq     int               `json:"seq"`
			Indexes []json.RawMessage `json:"imageIndexes"`
		} `json:"targets"`
	}
	decoder := json.NewDecoder(bytes.NewReader(event.Data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&data) != nil || len(data.Targets) == 0 {
		return corrupt
	}
	nodes := make(map[int]int, len(surface.nodes))
	for i, node := range surface.nodes {
		nodes[node.seq] = i
	}
	updates := make(map[int]harness.Message, len(data.Targets))
	for _, target := range data.Targets {
		position, current := nodes[target.Seq]
		if !current || len(target.Indexes) == 0 {
			return corrupt
		}
		if _, duplicate := updates[position]; duplicate {
			return corrupt
		}
		var indexes []int
		for _, value := range target.Indexes {
			raw := string(value)
			index, err := strconv.Atoi(raw)
			if err != nil || index < 0 || raw != strconv.Itoa(index) {
				return corrupt
			}
			indexes = append(indexes, index)
		}
		projected, err := harness.ApplyImageOffload(surface.nodes[position].message, indexes)
		if err != nil {
			return err
		}
		updates[position] = projected
	}
	for position, message := range updates {
		surface.nodes[position].message = message
	}
	return nil
}

func (s *sdkSession) recordImageOffload(count, summaryCut int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.runtime.ctx.Err(); err != nil {
		return err
	}
	surface, err := s.readSurfaceLocked()
	if err != nil {
		return err
	}
	nodes := surface.nodes
	if summaryCut > 0 {
		if summaryCut > len(nodes) {
			return harness.Code("session_corrupt")
		}
		nodes = nodes[:summaryCut]
	}
	var targets []sdkOffloadTarget
	for _, node := range nodes {
		indexes := harness.SelectImages(node.message, count)
		if len(indexes) == 0 {
			continue
		}
		targets = append(targets, sdkOffloadTarget{node.seq, indexes})
		count -= len(indexes)
		if count == 0 {
			break
		}
	}
	if count != 0 || len(targets) == 0 {
		return harness.Code("session_corrupt")
	}
	if err := s.runtime.ctx.Err(); err != nil {
		return err
	}
	if err := s.recordLocked("image/offload", map[string]any{"targets": targets}, true); err != nil {
		return err
	}
	s.offloaded = true
	s.requests.seriesPending = true
	return nil
}
