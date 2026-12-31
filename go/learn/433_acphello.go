package learn

import "slices"

type EditorReply struct {
	Version int
	Image   bool
}

// store means the attachment service accepts at least one ACP image format.
// A nil modality list models a lookup that did not produce an answer.
func EditorHello(requested int, store bool, modalities []string) EditorReply {
	answer := EditorReply{Version: 1}
	if !store || modalities == nil {
		return answer
	}
	answer.Image = slices.Contains(modalities, "image")
	return answer
}
