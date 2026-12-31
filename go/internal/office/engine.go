package office

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type limits struct{ count, pixels, dimension, bytes int }
type problem struct{ code, text string }

var invalidOutput = &problem{"OFFICE_INVALID_OUTPUT", "The converter returned unreadable output."}
var unavailable = &problem{"OFFICE_UNAVAILABLE", "The document converter is unavailable. Tell the user this operation is unavailable, or retry later if the cause may be temporary; do not substitute system soffice, npx, or another converter."}
var tooLarge = &problem{"OFFICE_OUTPUT_TOO_LARGE", "The output is too large. Select fewer pages, a smaller range, or a lower dpi."}
var timedOut = &problem{"OFFICE_TIMEOUT", "The document operation timed out."}

type image struct {
	Page               int
	Range, Sheet, Path string
	png                []byte
}

func (i image) label() string {
	if i.Page != 0 {
		return fmt.Sprintf("Page %d", i.Page)
	}
	if i.Sheet != "" {
		return strings.TrimSpace("Sheet \"" + i.Sheet + "\" " + i.Range)
	}
	return "Image"
}

type conversion struct {
	PageCount, DPI int
	MissingFonts   []string
	Images         []image
	renderer       string
	data           []byte
}

// This is the official converter CLI, independent of either SDK port.
// Never search the model's working directory for a local implementation.
func converter() []string {
	var roots []string
	if exe, err := os.Executable(); err == nil {
		roots = append(roots, filepath.Dir(filepath.Dir(exe)))
	}
	if _, file, _, ok := runtime.Caller(0); ok && filepath.IsAbs(file) {
		roots = append(roots, filepath.Clean(filepath.Join(filepath.Dir(file), "../../..")))
	}
	node, err := exec.LookPath("node")
	if err == nil && filepath.IsAbs(node) {
		for _, root := range roots {
			cli := filepath.Join(root, "node_modules", "@deepseek-ai", "libreoffice-kit", "lib", "cli.js")
			if info, e := os.Stat(cli); e == nil && info.Mode().IsRegular() {
				return []string{node, cli}
			}
		}
	}
	if bin, err := exec.LookPath("dsoffice"); err == nil && filepath.IsAbs(bin) {
		return []string{bin}
	}
	return nil
}

type limitedBuffer struct {
	data     bytes.Buffer
	limit    int
	overflow bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.data.Len() {
		b.overflow = true
		return 0, io.ErrShortWrite
	}
	return b.data.Write(p)
}

func runCommand(ctx context.Context, dir string, argv []string, cap int) ([]byte, *problem) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.WaitDelay = 2 * time.Second
	// Model credentials have no role in a local conversion.
	cmd.Env = []string{"LC_ALL=C", "LANG=C"}
	for _, name := range []string{"PATH", "HOME", "TMPDIR", "TEMP", "TMP", "USERPROFILE", "SystemRoot", "WINDIR", "LOCALAPPDATA", "APPDATA", "FONTCONFIG_PATH", "FONTCONFIG_FILE", "XDG_CACHE_HOME"} {
		if v, ok := os.LookupEnv(name); ok {
			cmd.Env = append(cmd.Env, name+"="+v)
		}
	}
	out, diag := &limitedBuffer{limit: cap}, &limitedBuffer{limit: 8192}
	cmd.Stdout, cmd.Stderr = out, diag
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, timedOut
		}
		if out.overflow {
			return nil, tooLarge
		}
		var fault struct{ Code string }
		_ = json.Unmarshal(diag.data.Bytes(), &fault)
		switch fault.Code {
		case "unavailable":
			return nil, unavailable
		case "timeout":
			return nil, timedOut
		case "invalid-output":
			return nil, invalidOutput
		case "output-too-large":
			return nil, tooLarge
		case "invalid-document", "unsupported-format", "invalid-request", "input-too-large":
			return nil, &problem{"OFFICE_" + strings.ReplaceAll(strings.ToUpper(fault.Code), "-", "_"), "The document operation was rejected."}
		}
		return nil, &problem{"OFFICE_CONVERSION_FAILED", "LibreOffice conversion failed."}
	}
	return out.data.Bytes(), nil
}

// The converter produces only fresh regular files in a private directory.
// Verify its report and byte budget before publishing any attachments.
func readOutput(root, name string, maxBytes int) ([]byte, *problem) {
	if !filepath.IsLocal(name) {
		return nil, invalidOutput
	}
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, invalidOutput
	}
	defer dir.Close()
	info, err := dir.Lstat(name)
	if err != nil || !info.Mode().IsRegular() || info.Size() < 1 {
		return nil, invalidOutput
	}
	if info.Size() > int64(maxBytes) {
		return nil, tooLarge
	}
	b, err := dir.ReadFile(name)
	if err != nil || int64(len(b)) != info.Size() {
		return nil, invalidOutput
	}
	return b, nil
}
func (result *conversion) validate(bounds limits) *problem {
	if len(result.Images) == 0 || result.PageCount < 1 || result.DPI < 1 {
		return invalidOutput
	}
	if len(result.Images) > bounds.count {
		return tooLarge
	}
	remaining := bounds.bytes
	for _, img := range result.Images {
		header, e := png.DecodeConfig(bytes.NewReader(img.png))
		if e != nil {
			return invalidOutput
		}
		if header.Width > bounds.dimension || header.Height > bounds.dimension || header.Width*header.Height > bounds.pixels || len(img.png) > remaining {
			return tooLarge
		}
		remaining -= len(img.png)
	}
	return nil
}

func convert(parent context.Context, r request, data []byte, bounds limits) (conversion, *problem) {
	ctx, cancel := context.WithTimeout(parent, time.Minute)
	defer cancel()
	var result conversion
	tmp, err := os.MkdirTemp("", "dsh-office-")
	if err != nil {
		return result, unavailable
	}
	defer os.RemoveAll(tmp)
	dir, err := filepath.EvalSymlinks(tmp)
	if err != nil {
		return result, invalidOutput
	}
	input := filepath.Join(dir, "input."+r.ext)
	if os.WriteFile(input, data, 0600) != nil {
		return result, invalidOutput
	}
	if r.ext == "pdf" && r.renderer != "libreoffice" {
		if info, err := exec.LookPath("pdfinfo"); err == nil {
			if ppm, err := exec.LookPath("pdftoppm"); err == nil {
				return poppler(ctx, info, ppm, dir, input, r, bounds)
			}
		}
		if r.renderer == "poppler" {
			return result, &problem{"OFFICE_UNAVAILABLE", "Poppler is unavailable. Omit renderer, or choose libreoffice."}
		}
	}
	cmd := converter()
	if len(cmd) == 0 {
		return result, unavailable
	}
	cmd = append(cmd, r.op, "--input", input, "--timeout-ms", "60000", "--max-input-bytes", strconv.Itoa(inputLimit), "--max-output-bytes", strconv.Itoa(outputLimit))
	rendering := r.op == "render"
	output := "output." + r.format
	images := filepath.Join(dir, "images")
	if rendering {
		cmd = append(cmd, "--output-dir", images, "--max-pages", strconv.Itoa(bounds.count), "--max-pixels", strconv.Itoa(bounds.pixels), "--max-dimension", strconv.Itoa(bounds.dimension))
	} else {
		cmd = append(cmd, "--output", filepath.Join(dir, output))
	}
	meta, issue := runCommand(ctx, dir, append(cmd, r.options()...), 1<<20)
	if issue != nil {
		return result, issue
	}
	if json.Unmarshal(meta, &result) != nil {
		return result, invalidOutput
	}
	if !rendering {
		result.data, issue = readOutput(dir, output, outputLimit)
		return result, issue
	}
	result.renderer = "libreoffice"
	remaining := bounds.bytes
	for i, row := range result.Images {
		if filepath.Dir(row.Path) != images {
			return result, invalidOutput
		}
		data, problem := readOutput(dir, filepath.Join("images", filepath.Base(row.Path)), remaining)
		if problem != nil {
			return result, problem
		}
		remaining -= len(data)
		result.Images[i].png = data
	}
	return result, result.validate(bounds)
}
