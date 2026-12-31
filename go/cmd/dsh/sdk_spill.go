package main

import (
	"encoding/json"
	"fmt"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/spill"
)

func configureSpill(c *spill.Config, id string, fields map[string]any) bool {
	if id == "spill-local" {
		c.Enabled, c.Days = true, 30
		for key, v := range fields {
			switch key {
			case "root":
				path, ok := v.(string)
				if !ok || strings.TrimSpace(path) == "" || strings.ContainsRune(path, 0) {
					return false
				}
				c.Root = path
			case "cleanupPeriodDays":
				n, ok := catalogIntegerWithZero(v, true)
				if !ok || n > 100000000 {
					return false
				}
				c.Days = int(n)
			default:
				return false
			}
		}
		return true
	}
	if len(fields) == 0 {
		return true
	}
	n, ok := catalogIntegerWithZero(fields["maxInlineTokens"], true)
	if len(fields) != 1 || !ok || n > 9007199254740991 || int64(int(n)) != n {
		return false
	}
	tokens := int(n)
	c.Tokens = &tokens
	return true
}

func (s *sdkSession) archiveForRead(path string) string {
	return s.runtime.spills.ReadDir(s.id, path)
}

// Search pages own a separate result limit. Only an accepted tool result
// may materialize a page, which the general content policy can then bound.
func (s *sdkSession) formatTool(call harness.ToolCall, out harness.ToolOutput) harness.ToolOutput {
	files := s.runtime.spills
	if files == nil {
		return out
	}
	if page := out.Page; page != nil {
		if saved, err := files.Save(s.id, page.Name, page.Full()); err == nil {
			out.Text = page.WithLocator(saved.Locator, spill.Hint)
		}
		out.Page = nil
	}
	if files.Config.Tokens == nil || call.Function.Name == "read" {
		return out
	}
	content := s.priceResult(out)
	if content == nil {
		return out
	}
	shortened := files.Bound(s.id, call.Function.Name, content)
	if shortened == nil {
		return out
	}
	if len(shortened) == 1 && shortened[0].Image == nil {
		out.Text = shortened[0].Text
		if out.Blocks != nil {
			out.Blocks = []harness.UserBlock{{Type: "text", Text: &shortened[0].Text}}
		}
		return out
	}
	var blocks []harness.UserBlock
	for _, b := range shortened {
		if b.Image == nil {
			blocks = append(blocks, harness.UserBlock{Type: "text", Text: &b.Text})
		} else {
			blocks = append(blocks, out.Blocks[b.Image.Index])
		}
	}
	out.Text, out.Blocks = "", blocks
	return out
}

func (s *sdkSession) priceResult(out harness.ToolOutput) []spill.Block {
	if out.Blocks == nil {
		return []spill.Block{{Text: out.Text}}
	}
	var result []spill.Block
	r := s.runtime
	for i, b := range out.Blocks {
		switch {
		case b.Type == "text" && b.Text != nil:
			result = append(result, spill.Block{Text: *b.Text})
		case b.Type == "image" && b.Attachment != nil && sdkMessagesProvider(s.routeOwner().provider):
			ref := *b.Attachment
			path := harness.ResolveImageRequestStore(r.images).DisplayObjectPath(ref)
			if path == "" {
				return nil
			}
			policy := s.routeOwner().imagePolicy(s.activeModel())
			size, visual := ref.ImageSize, 0
			if policy != nil {
				size = policy.Dimensions(size)
				visual = harness.VisionImageTokens(size)
			}
			text := harness.RequestImageText(path, ref, size, policy != nil, false)
			encoded, _ := json.Marshal(path)
			link := fmt.Sprintf("\n[Image: %s; %s; %dx%d. Use read_image to view it.]\n", encoded, ref.MediaType, ref.Width, ref.Height)
			result = append(result, spill.Block{Image: &spill.Picture{Index: i, Tokens: visual + spill.Price(spill.Block{Text: text}), Link: link}})
		default:
			return nil
		}
	}
	return result
}
