package harness

import "slices"

// AssistantReplay retains only the model and index-aligned native metadata.
// SDK timeline events are its durable source for successful and failed turns.
type AssistantReplay struct {
	model  string
	blocks []AssistantBlock
}

func ReplayForAssistant(message Message) AssistantReplay {
	if message.ReplayModel == "" {
		return AssistantReplay{}
	}
	replay := AssistantReplay{model: message.ReplayModel, blocks: make([]AssistantBlock, len(message.Blocks))}
	for i, block := range message.Blocks {
		replay.blocks[i] = AssistantBlock{Type: block.Type, Signature: block.Signature}
	}
	return replay
}

func ReplayForTurn(messages []Message) []AssistantReplay {
	var history []AssistantReplay
	for _, message := range messages {
		if message.Role == "assistant" {
			history = append(history, ReplayForAssistant(message))
		}
	}
	return history
}

func withoutReplay(message Message) Message {
	message.ReplayModel = ""
	for i, block := range message.Blocks {
		if block.Signature == nil {
			continue
		}
		message.Blocks = slices.Clone(message.Blocks)
		for j := i; j < len(message.Blocks); j++ {
			message.Blocks[j].Signature = nil
		}
		break
	}
	return message
}

func (replay AssistantReplay) apply(message Message) Message {
	message = withoutReplay(message)
	if replay.model == "" || len(message.Blocks) != len(replay.blocks) {
		return message
	}
	for i, block := range replay.blocks {
		if block.Type != message.Blocks[i].Type {
			return message
		}
	}
	message.ReplayModel = replay.model
	message.Blocks = slices.Clone(message.Blocks)
	for i, block := range replay.blocks {
		message.Blocks[i].Signature = block.Signature
	}
	return message
}

func appendSDKRecord(history []Message, record Record, replay []AssistantReplay) []Message {
	next := 0
	for _, message := range record.Messages {
		if message.Role == "assistant" {
			var metadata AssistantReplay
			if next < len(replay) {
				metadata = replay[next]
			}
			message = metadata.apply(message)
			next++
		}
		history = append(history, message)
	}
	return history
}
