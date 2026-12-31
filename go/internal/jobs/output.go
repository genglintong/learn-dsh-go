package jobs

import (
	"fmt"
	"os"
	"strings"
	"unicode/utf8"
)

// Tail drops a partial leading rune. A trailing partial rune may be completed
// by the next pipe write. Consumers never publish a partial UTF-8 character.
func Tail(data []byte, limit int) []byte {
	if len(data) <= limit {
		return data
	}
	data = data[len(data)-limit:]
	for len(data) > 0 && !utf8.RuneStart(data[0]) {
		data = data[1:]
	}
	return data
}

type piece struct {
	stderr bool
	data   []byte
}
type delta struct {
	chunks      []piece
	size, total int
	gap         bool
}

func (d *delta) push(stderr bool, data []byte, limit int) {
	if len(data) == 0 {
		return
	}
	d.total += len(data)
	d.size += len(data)
	d.chunks = append(d.chunks, piece{stderr, append([]byte(nil), data...)})
	d.trim(limit)
}
func (d *delta) trim(limit int) {
	for d.size > limit {
		first := &d.chunks[0]
		drop := d.size - limit
		d.gap = true
		if len(d.chunks) > 1 || drop >= len(first.data) {
			d.size -= len(first.data)
			d.chunks[0] = piece{}
			d.chunks = d.chunks[1:]
			continue
		}
		keep := Tail(first.data, len(first.data)-drop)
		d.size -= len(first.data) - len(keep)
		first.data = append([]byte(nil), keep...)
	}
}
func (d *delta) take(paths []string) string {
	var out, err strings.Builder
	for _, p := range d.chunks {
		if p.stderr {
			err.Write(p.data)
		} else {
			out.Write(p.data)
		}
	}
	text := channels(out.String(), err.String())
	if d.gap {
		path := strings.Join(paths, ", ")
		if path == "" {
			path = "(unavailable)"
		}
		text = line(text, "[some output was dropped from memory; full output: "+path+"]")
	}
	d.chunks = nil
	d.size = 0
	d.gap = false
	return strings.ToValidUTF8(text, "�")
}

type stream struct {
	dir                    string
	tail                   []byte
	truncated, unavailable bool
	file                   *os.File
	path                   string
	total, seen            int
}

func (s *stream) discard() {
	if s.file != nil {
		_ = s.file.Close()
		s.file = nil
	}
	if s.path != "" {
		_ = os.Remove(s.path)
		s.path = ""
	}
	if s.dir != "" {
		_ = os.Remove(s.dir)
		s.dir = ""
	}
	s.unavailable = true
}
func (s *stream) append(data []byte, c Config) {
	s.total += len(data)
	if s.total > c.MaxOutput {
		s.truncated = true
		if s.total > c.MaxSpill {
			s.discard()
		}
		if s.file == nil && !s.unavailable {
			var f *os.File
			var err error
			s.dir, err = os.MkdirTemp("", "dsh-subprocess-*")
			if err == nil {
				f, err = os.CreateTemp(s.dir, "dsh-subprocess-*.log")
			}
			if err == nil {
				s.file = f
				s.path = f.Name()
				_, err = f.Write(s.tail)
			}
			if err != nil {
				s.discard()
			}
		}
		if s.file != nil {
			if _, err := s.file.Write(data); err != nil {
				s.discard()
			}
		}
	}
	s.tail = Tail(append(s.tail, data...), c.MaxOutput)
}

// pull copies one source in a single polling round. A lost prefix is
// visible even if the ring itself has enough room for the surviving tail.
func (s *stream) pull(d *delta, stderr bool, limit int, final bool) ([]byte, bool) {
	n := s.total - s.seen
	if n <= 0 {
		return nil, false
	}
	gap := n > len(s.tail)
	if gap {
		n = len(s.tail)
		d.gap = true
	}
	b := s.tail[len(s.tail)-n:]
	// A pipe write may end part way through a rune. Leave that prefix
	// for the next poll, without delaying complete bytes before it.
	if !final && len(b) > 0 {
		last := len(b) - 1
		for last > 0 && !utf8.RuneStart(b[last]) {
			last--
		}
		if !utf8.FullRune(b[last:]) {
			b = b[:last]
		}
	}
	d.push(stderr, b, limit)
	s.seen = s.total - n + len(b)
	return b, gap
}

func (s *stream) close() {
	if s.file != nil {
		if err := s.file.Close(); err != nil {
			s.discard()
		}
		s.file = nil
	}
}
func (s *stream) text() string {
	text := strings.ToValidUTF8(string(s.tail), "�")
	if !s.truncated {
		return text
	}
	path := s.path
	if path == "" {
		path = "(unavailable)"
	}
	return text + "\n[output truncated; full output: " + path + "]"
}
func line(body, marker string) string {
	if body == "" || strings.HasSuffix(body, "\n") {
		return body + marker
	}
	return body + "\n" + marker
}
func channels(out, err string) string {
	if err == "" {
		return out
	}
	return line(out, "[stderr]\n"+err)
}

func (j *job) foreground(timed bool, ms int) string {
	body := channels(j.out.text(), j.err.text())
	if body == "" {
		body = "(no output)"
	}
	if timed {
		body = line(body, fmt.Sprintf("[timed out after %dms]", ms))
	}
	if j.signal != "" {
		body = line(body, "[killed by signal: "+j.signal+"]")
	} else if j.exit != 0 {
		body = line(body, fmt.Sprintf("[exit code: %d]", j.exit))
	}
	return body
}

func (j *job) read() string {
	j.advanceCursor()
	if j.taskCancel != nil {
		result := j.result
		j.result = ""
		body := j.buffer.take(nil)
		if body != "" && result != "" {
			return line(body, result)
		}
		return body + result
	}
	var paths []string
	for _, path := range []string{j.out.path, j.err.path} {
		if path != "" {
			paths = append(paths, path)
		}
	}
	return j.buffer.take(paths)
}

func (j *job) statusLine() string {
	detail := ""
	if j.active() && j.progress != "" {
		detail = ", " + j.progress
	} else if j.detail != "" {
		detail = ", " + j.detail
	}
	return "[status: " + j.status + detail + "]"
}

type Notice struct{ Summary, Text string }

func (j *job) notice(inlineBytes int) Notice {
	label := strings.TrimLeft(j.label, " \t\n\r")
	if first, _, more := strings.Cut(label, "\n"); more {
		label = first + "…"
	}
	summary := func(s string) string {
		r := []rune(s)
		if len(r) > 512 {
			return string(r[:511]) + "…"
		}
		return s
	}
	head := "background job " + j.id + " (" + j.kind + ": " + summary(label) + ") finished " + j.statusLine()
	n := Notice{Summary: summary(j.kind + " " + j.label + " " + j.statusLine()), Text: head + ". Read its output with job_output."}
	if inlineBytes > 0 && j.buffer.total+len(j.result) <= inlineBytes {
		j.held = j.read()
		body := head + ". No new output."
		if j.held != "" {
			body = head + ". Output:\n" + strings.TrimSuffix(j.held, "\n")
		}
		if len(body) <= inlineBytes {
			n.Text = body
			j.inline = true
		}
	}
	return n
}
