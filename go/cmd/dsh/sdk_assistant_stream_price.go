package main

import (
	"encoding/json"
	"strings"

	"dsh-lesson/harness"
)

type sdkAnchorChunk struct {
	Type           string          `json:"type"`
	Index          *float64        `json:"index"`
	BlockType      string          `json:"blockType"`
	Block          json.RawMessage `json:"block"`
	Text           string          `json:"text"`
	Name           string          `json:"name"`
	ArgumentsDelta string          `json:"argumentsDelta"`
	Reason         struct {
		Kind string `json:"kind"`
	} `json:"reason"`
}

type sdkAnchorRecord struct {
	Type  string          `json:"type"`
	Index *float64        `json:"index"`
	Chunk *sdkAnchorChunk `json:"chunk"`
	Texts []string        `json:"texts"`
	Name  string          `json:"name"`
	Args  []string        `json:"args"`
}

func (record sdkAnchorRecord) delta() (sdkAnchorChunk, error) {
	switch record.Type {
	case "chunk":
		if record.Chunk != nil {
			return *record.Chunk, nil
		}
	case "text-chunks":
		return sdkAnchorChunk{Type: "text-delta", Index: record.Index, Text: strings.Join(record.Texts, "")}, nil
	case "reasoning-chunks":
		return sdkAnchorChunk{Type: "reasoning-delta", Index: record.Index, Text: strings.Join(record.Texts, "")}, nil
	case "tool-call-chunks":
		return sdkAnchorChunk{Type: "tool-call-delta", Index: record.Index, Name: record.Name, ArgumentsDelta: strings.Join(record.Args, "")}, nil
	}
	return sdkAnchorChunk{}, harness.Code("session_corrupt")
}

type sdkAnchorBlock struct {
	kind   string
	text   strings.Builder
	name   string
	args   strings.Builder
	closed json.RawMessage
}

// Price the assembled provider output, which may differ from the durable reply.
func sdkAssistantStreamTokens(stream []sdkAnchorRecord) (int, error) {
	partials := make(map[float64]*sdkAnchorBlock)
	var truncated bool
	for _, record := range stream {
		chunk, err := record.delta()
		if err != nil {
			return 0, err
		}
		switch chunk.Type {
		case "usage":
			continue
		case "finish":
			truncated = chunk.Reason.Kind == "max-tokens"
			continue
		}
		if chunk.Index == nil || !sdkTokenCount(*chunk.Index) {
			return 0, harness.Code("session_corrupt")
		}
		partial := partials[*chunk.Index]
		if partial == nil {
			partial = &sdkAnchorBlock{}
			partials[*chunk.Index] = partial
		}
		if partial.closed != nil {
			continue // The first block-end is authoritative.
		}
		switch chunk.Type {
		case "block-start":
			if partial.kind == "" {
				partial.kind = chunk.BlockType
			}
		case "block-end":
			if len(chunk.Block) == 0 || chunk.Block[0] != '{' {
				return 0, harness.Code("session_corrupt")
			}
			partial.closed = chunk.Block
		case "text-delta", "reasoning-delta":
			if partial.kind == "" {
				partial.kind = strings.TrimSuffix(chunk.Type, "-delta")
			}
			partial.text.WriteString(chunk.Text)
		case "tool-call-delta":
			if partial.kind == "" {
				partial.kind = "tool-call"
			}
			if chunk.Name != "" {
				partial.name = chunk.Name
			}
			partial.args.WriteString(chunk.ArgumentsDelta)
		default:
			return 0, harness.Code("session_corrupt")
		}
	}
	tokens := 0
	for _, partial := range partials {
		price, err := partial.tokens(truncated)
		if err != nil {
			return 0, err
		}
		tokens += price
	}
	if tokens > 0 {
		tokens += 4 // The role frame exists only for a nonempty assembled reply.
	}
	return tokens, nil
}

func (partial *sdkAnchorBlock) tokens(truncated bool) (int, error) {
	if partial.closed != nil {
		var closed sdkPricedBlock
		if json.Unmarshal(partial.closed, &closed) != nil {
			return 0, harness.Code("session_corrupt")
		}
		if closed.Type == "tool-call" && truncated {
			return 0, nil
		}
		return closed.tokens(partial.closed)
	}
	switch partial.kind {
	case "text", "reasoning":
		return 4 + textTokens(partial.text.String()), nil
	case "tool-call":
		if truncated {
			return 0, nil
		}
		return 4 + textTokens(partial.name) + textTokens(partial.args.String()), nil
	default:
		return 0, harness.Code("session_corrupt")
	}
}
