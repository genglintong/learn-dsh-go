package jobs

import (
	"strings"
)

// Offsets refer to the untrimmed UTF-8 stream. A caller resuming inside
// a chunk gets that entire surviving chunk, including its original offset.
type Chunk struct {
	At        int64  `json:"at"`
	Text      string `json:"text"`
	Channel   string `json:"channel,omitempty"`
	GapBefore bool   `json:"gapBefore,omitempty"`
}
type OutputRead struct {
	Chunks []Chunk `json:"chunks"`
	Next   int64   `json:"next"`
	Lossy  bool    `json:"lossy"`
}
type outputRing struct {
	chunks          []Chunk
	earliest, total int64
}

func (b *outputRing) append(c Chunk, cap int) bool {
	if c.Text == "" {
		return false
	}
	c.Text = strings.ToValidUTF8(c.Text, "�")
	c.At = b.total
	b.total += int64(len(c.Text))
	b.chunks = append(b.chunks, c)
	b.trim(cap)
	return true
}
func (b *outputRing) trim(cap int) {
	for len(b.chunks) > 1 && b.total-b.earliest > int64(cap) {
		b.chunks[0] = Chunk{}
		b.chunks = b.chunks[1:]
		b.earliest = b.chunks[0].At
	}
	if len(b.chunks) == 1 && len(b.chunks[0].Text) > cap {
		head := &b.chunks[0]
		head.Text = string(Tail([]byte(head.Text), max(0, cap)))
		head.At = b.total - int64(len(head.Text))
		head.GapBefore = true
		b.earliest = head.At
	}
}
func (b *outputRing) readFrom(from int64) OutputRead {
	rows := []Chunk{}
	for _, c := range b.chunks {
		if c.At+int64(len(c.Text)) > from {
			rows = append(rows, c)
		}
	}
	return OutputRead{rows, b.total, from < b.earliest}
}

func (j *job) advanceCursor() {
	j.cursor = j.ring.total
	if !j.active() {
		j.ring.trim(j.settledLimit)
	}
}
func (j *job) retainForReader() {
	// Never discard a still-retained byte solely because the child exited.
	j.ring.trim(max(j.settledLimit, int(j.ring.total-j.cursor)))
}
