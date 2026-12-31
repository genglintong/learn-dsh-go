package harness

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
)

type ImageOffloadRequired struct {
	Count          int
	representation string
}

func (failure ImageOffloadRequired) Error() string {
	return fmt.Sprintf("DeepSeek Messages %s request images exceed the route budget; %d more oldest occurrence(s) must be offloaded.",
		failure.representation, failure.Count)
}

type imageRequestBudget struct {
	count, countQuantum, inlineBytes, inlineQuantum int
}

func readImageRequestBudget() (imageRequestBudget, error) {
	budget := imageRequestBudget{count: 600, countQuantum: 20, inlineBytes: 20 << 20, inlineQuantum: 10 << 20}
	for _, limit := range []struct {
		env string
		to  *int
		max int
	}{
		{"DSH_MAX_IMAGES_PER_REQUEST", &budget.count, 600},
		{"DSH_IMAGE_OFFLOAD_COUNT_QUANTUM", &budget.countQuantum, 600},
		{"DSH_MAX_INLINE_REQUEST_IMAGE_BYTES", &budget.inlineBytes, 20 << 20},
		{"DSH_INLINE_IMAGE_OFFLOAD_BYTE_QUANTUM", &budget.inlineQuantum, 20 << 20},
	} {
		if value, present := os.LookupEnv(limit.env); present {
			number, err := strconv.Atoi(value)
			if err != nil || strconv.Itoa(number) != value || number < 1 || number > limit.max {
				return imageRequestBudget{}, Code("invalid_config")
			}
			*limit.to = number
		}
	}
	if budget.countQuantum > budget.count || budget.inlineQuantum > budget.inlineBytes {
		return imageRequestBudget{}, Code("invalid_config")
	}
	return budget, nil
}

func (budget imageRequestBudget) required(lengths []int, inline bool) error {
	if len(lengths) == 0 {
		return nil
	}
	maxBytes, byteQuantum := 128<<20, 64<<20
	representation := "raw"
	if inline {
		maxBytes, byteQuantum = budget.inlineBytes, budget.inlineQuantum
		representation = "base64"
	}
	var total int64
	for _, length := range lengths {
		total += int64(length)
	}
	roundUp := func(excess, quantum int64) int64 {
		return (max(excess, 0) + quantum - 1) / quantum * quantum
	}
	removeCount := roundUp(int64(len(lengths)-budget.count), int64(budget.countQuantum))
	removeBytes := roundUp(total-int64(maxBytes), int64(byteQuantum))
	var removed int64
	for count, length := range lengths {
		if int64(count) >= removeCount && (removeBytes == 0 || removed > removeBytes || byteQuantum == 1 && removed == removeBytes) {
			if count == 0 {
				return nil
			}
			return ImageOffloadRequired{Count: count, representation: representation}
		}
		removed += int64(length)
	}
	return ImageOffloadRequired{Count: len(lengths), representation: representation}
}

// SelectImages indexes occurrences within a single message, including prior omissions.
func SelectImages(message Message, limit int) []int {
	var indexes []int
	if (message.Role != "user" && message.Role != "tool") || limit <= 0 {
		return indexes
	}
	ordinal := 0
	for _, block := range message.InputBlocks() {
		if block.Type != "image" {
			continue
		}
		if _, offloaded := slices.BinarySearch(message.OffloadedImages, ordinal); !offloaded {
			indexes = append(indexes, ordinal)
			if len(indexes) == limit {
				break
			}
		}
		ordinal++
	}
	return indexes
}

// ApplyImageOffload projects a decision without mutating the admitted message.
func ApplyImageOffload(message Message, indexes []int) (Message, error) {
	available := SelectImages(message, len(message.InputBlocks()))
	result := slices.Clone(message.OffloadedImages)
	previous := -1
	for _, index := range indexes {
		if _, found := slices.BinarySearch(available, index); index <= previous || !found {
			return Message{}, Code("session_corrupt")
		}
		previous = index
		result = append(result, index)
	}
	slices.Sort(result)
	message.OffloadedImages = result
	return message, nil
}

// CompleteWithImageOffload lets compaction retry its summary after persisting
// each image selection. Ordinary SDK steps recover through their attempt handler.
func CompleteWithImageOffload(
	ctx context.Context, complete func(context.Context, []Message, []ToolDefinition) (Message, error),
	messages []Message, tools []ToolDefinition, record func(int) error,
) (Message, error) {
	for {
		answer, err := complete(ctx, messages, tools)
		var required ImageOffloadRequired
		if record == nil || !errors.As(err, &required) || required.Count <= 0 || ctx.Err() != nil {
			return answer, err
		}
		next := slices.Clone(messages)
		count := 0
		for i, message := range messages {
			indexes := SelectImages(message, required.Count-count)
			if len(indexes) == 0 {
				continue
			}
			projected, err := ApplyImageOffload(message, indexes)
			if err != nil {
				return Message{}, err
			}
			next[i] = projected
			count += len(indexes)
			if count == required.Count {
				break
			}
		}
		if count == 0 {
			return answer, err
		}
		if err := record(count); err != nil {
			return Message{}, err
		}
		if err := ctx.Err(); err != nil {
			return Message{}, err
		}
		copy(messages, next)
	}
}
