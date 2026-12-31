package main

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"dsh-lesson/harness"
)

const toolPruneMarker = "\n\n[... tool result middle pruned ...]\n\n"

type sdkToolPrunePolicy struct {
	threshold int
	head      int
	tail      int
}

func readToolPrunePolicy() (*sdkToolPrunePolicy, error) {
	switch os.Getenv("DSH_TOOL_RESULT_PRUNER") {
	case "":
		return nil, nil
	case "1":
	default:
		return nil, harness.Code("invalid_config")
	}
	policy := sdkToolPrunePolicy{threshold: 8192, head: 4096, tail: 1024}
	for _, field := range []struct {
		name   string
		target *int
	}{
		{"DSH_TOOL_PRUNE_THRESHOLD_CHARS", &policy.threshold},
		{"DSH_TOOL_PRUNE_HEAD_CHARS", &policy.head},
		{"DSH_TOOL_PRUNE_TAIL_CHARS", &policy.tail},
	} {
		if raw, present := os.LookupEnv(field.name); present {
			value, err := strconv.ParseUint(raw, 10, 53)
			if err != nil || strings.Trim(raw, "0123456789") != "" {
				return nil, harness.Code("invalid_config")
			}
			*field.target = int(value)
		}
	}
	if policy.head+len(toolPruneMarker)+policy.tail > policy.threshold {
		return nil, harness.Code("invalid_config")
	}
	return &policy, nil
}

func pruneToolContent(blocks []sdkBlock, count, head, tail int) []sdkBlock {
	result := make([]sdkBlock, 0, len(blocks))
	offset := 0
	marked := false
	for _, block := range blocks {
		if block.Type != "text" {
			result = append(result, block)
			continue
		}
		points := []rune(*block.Text)
		end := offset + len(points)
		text := string(points[:min(len(points), max(0, head-offset))])
		if !marked && offset < count-tail && end > head {
			text += toolPruneMarker
			marked = true
		}
		text += string(points[min(len(points), max(0, count-tail-offset)):])
		if text != "" {
			block.Text = &text
			result = append(result, block)
		}
		offset = end
	}
	return result
}

// Only change message.content, including when a reader adds other event metadata.
func withPrunedToolContent(raw json.RawMessage, blocks []sdkBlock) (json.RawMessage, error) {
	var data, message map[string]json.RawMessage
	if json.Unmarshal(raw, &data) != nil || json.Unmarshal(data["message"], &message) != nil || message == nil {
		return nil, harness.Code("session_corrupt")
	}
	content, err := json.Marshal(blocks)
	if err != nil {
		return nil, err
	}
	message["content"] = content
	data["message"], err = json.Marshal(message)
	if err != nil {
		return nil, err
	}
	return json.Marshal(data)
}

type sdkPruneRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

type sdkPruneData struct {
	Range  sdkPruneRange `json:"shadowedRange"`
	Seqs   []int         `json:"shadowedSeqs"`
	Tokens int           `json:"shadowedTokenCount"`
}

func toolPruneData(node sdkSurfaceNode) sdkPruneData {
	return sdkPruneData{sdkPruneRange{node.seq, node.seq}, []int{node.seq}, node.structuralTokens}
}

func samePrunedJSON(left, right json.RawMessage) bool {
	var a, b any
	return json.Unmarshal(left, &a) == nil && json.Unmarshal(right, &b) == nil && reflect.DeepEqual(a, b)
}

func verifyToolPrune(marker, replacement sdkEvent, old sdkSurfaceNode, shortened harness.Message) error {
	corrupt := harness.Code("session_corrupt")
	op, ok := replacement.SurfaceOp.(map[string]any)
	priced := toolPruneData(old)
	expectedMarker, _ := json.Marshal(priced)
	// Older course logs used projected-message pricing in the prune marker.
	priced.Tokens = sdkMessageTokens(old.message)
	legacyMarker, _ := json.Marshal(priced)
	if marker.SurfaceOp != nil || len(marker.SourceEventSeqs) != 0 ||
		(!samePrunedJSON(marker.Data, expectedMarker) && !samePrunedJSON(marker.Data, legacyMarker)) ||
		!ok || op["op"] != "replace" || op["startSeq"] != float64(old.seq) || op["endSeq"] != float64(old.seq) ||
		!slices.Equal(replacement.SourceEventSeqs, []int{old.seq}) {
		return corrupt
	}
	original, _, err := readSDKToolResult(old.toolResult)
	if err != nil {
		return err
	}
	full, short := old.message.Content, shortened.Content
	count := utf8.RuneCountInString(full)
	if utf8.RuneCountInString(short) >= count {
		return corrupt
	}
	// Infer the retained lengths from the record, so replay is independent of current settings.
	for offset := 0; offset <= len(short); {
		index := strings.Index(short[offset:], toolPruneMarker)
		if index < 0 {
			break
		}
		index += offset
		head, tail := short[:index], short[index+len(toolPruneMarker):]
		if strings.HasPrefix(full, head) && strings.HasSuffix(full, tail) {
			content := pruneToolContent(original.Message.Content, count, utf8.RuneCountInString(head), utf8.RuneCountInString(tail))
			expected, err := withPrunedToolContent(old.toolResult, content)
			if err != nil {
				return err
			}
			if samePrunedJSON(replacement.Data, expected) {
				return nil
			}
		}
		offset = index + 1
	}
	return corrupt
}

func (s *sdkSession) pruneResultsLocked(surface sdkSurface) (bool, error) {
	policy := s.runtime.pruner
	if policy == nil {
		return false, nil
	}
	changed := false
	for _, node := range surface.nodes {
		if err := s.runtime.ctx.Err(); err != nil {
			return changed, err
		}
		if len(node.toolResult) == 0 {
			continue
		}
		count := utf8.RuneCountInString(node.message.Content)
		if count <= policy.threshold {
			continue
		}
		data, _, err := readSDKToolResult(node.toolResult)
		if err != nil {
			return changed, err
		}
		content := pruneToolContent(data.Message.Content, count, policy.head, policy.tail)
		replacementData, err := withPrunedToolContent(node.toolResult, content)
		if err != nil {
			return changed, err
		}
		prune, err := newSDKEvent(s.seq+1, "compaction/prune", toolPruneData(node))
		if err != nil {
			return changed, err
		}
		replacement, err := newSDKEvent(s.seq+2, "tool/result", replacementData)
		if err != nil {
			return changed, err
		}
		replacement.SurfaceOp = sdkReplace{Op: "replace", Start: node.seq, End: node.seq}
		replacement.SourceEventSeqs = []int{node.seq}
		if err := s.appendLocked(sdkEventRow{Event: prune, AfterUser: []sdkEvent{replacement}}, true); err != nil {
			return changed, err
		}
		s.compacted = true
		s.requests.seriesPending = true
		changed = true
	}
	return changed, nil
}

func (s *sdkSession) pruneOverflow() (bool, error) {
	if s.runtime.pruner == nil {
		return false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	surface, err := s.readSurfaceLocked()
	if err != nil {
		return false, err
	}
	return s.pruneResultsLocked(surface)
}
