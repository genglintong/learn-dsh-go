package office

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"dsh-lesson/harness"
	"dsh-lesson/internal/appspec"
	"dsh-lesson/internal/project"
	"dsh-lesson/internal/toolinput"
)

const inputLimit = 50 << 20
const outputLimit = 100 << 20

type Service struct {
	store             outputStore
	admitted, workers chan struct{}
}

func Open(home string) *Service {
	return &Service{store: outputStore{home: home}, admitted: make(chan struct{}, 10), workers: make(chan struct{}, 2)}
}
func (s *Service) Close() { s.store.close() }

type Agent struct {
	Owner, Model                            string
	AcceptImages                            bool
	Files                                   func() project.Access
	Images                                  harness.ImageStore
	Intake                                  harness.ImageIntakePolicy
	MaxImages, MaxImageBytes, MaxBatchBytes int64
}

func (a Agent) limits() limits {
	return limits{
		count: min(20, int(a.MaxImages)), pixels: min(8388608, int(a.Intake.MaxPixels)),
		dimension: min(8192, int(a.Intake.MaxDimension)), bytes: min(32<<20, int(a.MaxBatchBytes)),
	}
}
func (s *Service) Tools(a Agent) []harness.Tool {
	var tools []harness.Tool
	for _, name := range Names {
		tools = append(tools, harness.Tool{Definition: appspec.Definition(name), RunContent: func(ctx context.Context, args map[string]any) harness.ToolOutput {
			r, issue := parse(name, args)
			if issue != "" {
				return toolinput.Invalid(issue)
			}
			return s.run(ctx, a, r)
		}})
	}
	return tools
}
func failed(code, message string) harness.ToolOutput {
	return harness.ToolOutput{Text: "Error: " + message, Code: harness.Code(code), ErrorName: "OfficeToolError", OmitErrorReason: true}
}
func aborted() harness.ToolOutput {
	return harness.ToolOutput{Text: "Error: tool call aborted", Code: harness.ToolAborted, ErrorName: "AbortError"}
}

func (s *Service) run(ctx context.Context, a Agent, r request) harness.ToolOutput {
	path, data, problem := project.SnapshotBinary(ctx, a.Files(), r.input, inputLimit)
	failure := func(code, reason string) harness.ToolOutput {
		return failed(code, fmt.Sprintf("cannot %s \"%s\": %s", r.op, path, reason))
	}
	if problem != nil {
		if problem.Code == "FS_TOO_LARGE" {
			return failure("OFFICE_INPUT_TOO_LARGE", "The source exceeds the reserved byte capacity.")
		}
		return *problem
	}
	if r.op == "render" && !a.AcceptImages {
		return failure("MODEL_DOES_NOT_SUPPORT_IMAGES", "model \""+a.Model+"\" does not accept images")
	}
	select {
	case s.admitted <- struct{}{}:
		defer func() { <-s.admitted }()
	default:
		return failure("OFFICE_BUSY", "The document queue is full. Retry after other document operations finish.")
	}
	select {
	case s.workers <- struct{}{}:
		defer func() { <-s.workers }()
	case <-ctx.Done():
		return aborted()
	}
	result, err := convert(ctx, r, data, a.limits())
	if ctx.Err() != nil {
		return aborted()
	}
	if err != nil {
		return failure(err.code, err.text)
	}
	fonts := ""
	if len(result.MissingFonts) > 0 {
		fonts = "\nFonts not installed and substituted: " + strings.Join(result.MissingFonts, ", ") + "."
	}
	meta := map[string]any{"path": path}
	if r.op == "render" {
		resultText := fmt.Sprintf("Rendered %d image%s of %s (%d in the document) at %d DPI with %s.%s", len(result.Images), plural(len(result.Images)), path, result.PageCount, result.DPI, result.renderer, fonts)
		blocks := []harness.UserBlock{{Type: "text", Text: &resultText}}
		var prepared []harness.PreparedImage
		for _, image := range result.Images {
			if len(image.png) > int(a.MaxImageBytes) {
				return failure("OFFICE_OUTPUT_TOO_LARGE", fmt.Sprintf("an image exceeds the %d-byte image limit; select a smaller range or a lower dpi", a.MaxImageBytes))
			}
			value, e := harness.PrepareImage(image.png, "image/png", "", a.Intake)
			if e != nil {
				return failure("OFFICE_INVALID_OUTPUT", "The converter returned an invalid image.")
			}
			prepared = append(prepared, value)
			label := image.label()
			ref := value.Ref
			dimensions := fmt.Sprintf("%s: %dx%d px", label, ref.Width, ref.Height)
			blocks = append(blocks, harness.UserBlock{Type: "text", Text: &dimensions}, harness.UserBlock{Type: "image", Attachment: &ref})
		}
		for _, item := range prepared {
			if ctx.Err() != nil {
				return aborted()
			}
			if e := a.Images.Publish(item); e != nil {
				return failure("OFFICE_INVALID_OUTPUT", "The rendered attachment could not be stored.")
			}
		}
		text, _, _ := harness.UserContentText(blocks)
		return harness.ToolOutput{Text: text, Blocks: blocks, Meta: meta}
	}
	base := filepath.Base(path)
	file, e := s.store.save(a.Owner, strings.TrimSuffix(base, filepath.Ext(base))+"."+r.format, result.data)
	if e != nil {
		return failure("OFFICE_INVALID_OUTPUT", "The converted file could not be stored.")
	}
	meta["file"] = file
	verb := "Converted"
	if r.op == "recalculate" {
		verb = "Recalculated"
	}
	pages := ""
	if result.PageCount > 0 {
		pages = fmt.Sprintf(", %d page%s", result.PageCount, plural(result.PageCount))
	}
	body := fmt.Sprintf("%s %s to %s (%d bytes%s): %s\n", verb, path, r.format, len(result.data), pages, file) +
		"Copy this temporary file to its destination with the shell now; it may be deleted after a retention period or to free space, and is deleted when this conversation ends." + fonts
	return harness.ToolOutput{Text: body, Meta: meta}
}
func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
