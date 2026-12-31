package sessionexport

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"dsh-lesson/harness"
)

type attachment struct {
	kind, id, name, media string
	bytes                 int64
	raw                   Object
}
type references struct {
	order  []string
	stored map[string]attachment
}

func (r *references) blocks(raw any) {
	for _, item := range list(raw) {
		b := obj(item)
		ref := obj(b["attachment"])
		kind := text(b["type"])
		if ref == nil || (kind != "image" && kind != "file") {
			continue
		}
		a := attachment{kind: kind, id: text(ref["attachmentId"]), name: text(ref["name"]), media: text(ref["mediaType"]), raw: ref, bytes: -1}
		if n, ok := ref["bytes"].(json.Number); ok {
			if count, err := n.Int64(); err == nil {
				a.bytes = count
			}
		}
		key := kind + "\x00" + a.id
		if kind == "file" {
			key += "\x00" + a.name
		}
		if r.stored == nil {
			r.stored = map[string]attachment{}
		}
		if _, found := r.stored[key]; !found {
			r.order = append(r.order, key)
		}
		r.stored[key] = a
	}
}

func (r *references) event(e Object) {
	d := obj(e["data"])
	switch e["type"] {
	case "user/message", "tool/ptc-dispatch":
		r.blocks(d["content"])
	case "system/message", "developer/message", "tool/result", "team/message/queued":
		r.blocks(obj(d["message"])["content"])
	case "agent/inbox/spliced":
		for _, msg := range list(d["inserted"]) {
			r.blocks(obj(msg)["content"])
		}
	case "compaction/summary":
		r.blocks(d["summary"])
		r.blocks(d["rawOutput"])
	case "assistant/message", "assistant/attempt":
		if e["type"] == "assistant/message" {
			r.blocks(obj(d["message"])["content"])
		}
		for _, item := range list(d["stream"]) {
			row := obj(item)
			chunk := obj(row["chunk"])
			if row["type"] == "chunk" && chunk["type"] == "block-end" {
				r.blocks([]any{chunk["block"]})
			}
		}
	}
}

var digestID = regexp.MustCompile("^sha256:[0-9a-f]{64}$")
var reserved = regexp.MustCompile("(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])$")
var extensions = map[string]string{"image/jpeg": "jpg", "image/png": "png", "image/webp": "webp", "image/gif": "gif"}

func fileLeaf(name string) bool {
	stem, _, _ := strings.Cut(name, ".")
	return name != "" && len(name) <= 255 && name == trim(name) && !strings.HasSuffix(name, ".") && !reserved.MatchString(strings.TrimRight(stem, ". ")) && !strings.ContainsAny(name, "/\\<>:\"|?*") && !strings.ContainsFunc(name, func(r rune) bool { return r < 32 || r == 127 })
}
func (a attachment) path() (string, bool) {
	if !digestID.MatchString(a.id) || a.bytes < 0 {
		return "", false
	}
	if a.kind == "image" {
		ext := extensions[a.media]
		if ext == "" {
			return "", false
		}
		return "media/" + a.id + "." + ext, true
	}
	if !fileLeaf(a.name) {
		return "", false
	}
	hash := a.id[7:]
	return "files/" + hash[:2] + "/" + hash + "/" + a.name, true
}

func openObject(home, path string) (*os.File, error) {
	if home == "" {
		return nil, os.ErrNotExist
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	current := ""
	for _, part := range strings.Split("attachments/v1/"+path, "/") {
		current = filepath.Join(current, part)
		info, err := root.Lstat(current)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, invalid
		}
	}
	info, err := root.Lstat(current)
	if err != nil || !info.Mode().IsRegular() {
		return nil, invalid
	}
	f, err := root.Open(current)
	if err != nil {
		return nil, err
	}
	actual, err := f.Stat()
	if err != nil || !os.SameFile(info, actual) {
		f.Close()
		return nil, invalid
	}
	return f, nil
}

// Verify byte count and digest while applying the caller's backpressure.
func copyFile(ctx context.Context, out io.Writer, src io.Reader, expected string, size int64) error {
	hash := sha256.New()
	buf := make([]byte, 64<<10)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := src.Read(buf)
		if n > 0 {
			size -= int64(n)
			if size < 0 {
				return invalid
			}
			hash.Write(buf[:n])
			written, writeErr := out.Write(buf[:n])
			if writeErr != nil {
				return writeErr
			}
			if written != n {
				return io.ErrShortWrite
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	if size != 0 || fmt.Sprintf("sha256:%x", hash.Sum(nil)) != expected {
		return invalid
	}
	return ctx.Err()
}

func (a *archive) add(home, path string, ref attachment) error {
	if ref.kind == "image" {
		if home == "" {
			return os.ErrNotExist
		}
		var image harness.ImageRef
		raw, err := json.Marshal(ref.raw)
		if err != nil || json.Unmarshal(raw, &image) != nil || !image.Valid() {
			return harness.Code("invalid_attachment_ref")
		}
		data, err := harness.NewDSHImageStore(home, "").Read(image)
		if err != nil {
			return err
		}
		w, err := a.entry(path)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	file, err := openObject(home, path)
	if err != nil {
		return err
	}
	defer file.Close()
	w, err := a.entry(path)
	if err != nil {
		return err
	}
	return copyFile(a.ctx, w, file, ref.id, ref.bytes)
}

func (a *archive) attachments(home string) error {
	var missing []string
	for _, kind := range []string{"image", "file"} {
		for _, key := range a.refs.order {
			if err := a.ctx.Err(); err != nil {
				return err
			}
			item := a.refs.stored[key]
			if item.kind != kind {
				continue
			}
			path, ok := item.path()
			if !ok {
				missing = append(missing, "invalid-"+kind+"\tInvalid attachment reference.")
				continue
			}
			err := a.add(home, path, item)
			switch {
			case err == nil:
			case errors.Is(err, os.ErrNotExist) || err == harness.Code("attachment_missing"):
				message := "Attachment object is missing."
				if kind == "file" {
					message = "File attachment object is missing."
				}
				missing = append(missing, path+"\t"+message)
			case err == harness.Code("invalid_attachment_ref"):
				missing = append(missing, path+"\tInvalid attachment reference.")
			default:
				return err
			}
		}
	}
	if len(missing) > 0 {
		w, err := a.entry("attachments-missing.txt")
		if err != nil {
			return err
		}
		_, err = io.WriteString(w, strings.Join(missing, "\n")+"\n")
		return err
	}
	return nil
}
