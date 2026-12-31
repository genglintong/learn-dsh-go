// Package office owns per-agent document tools. Both the input path and
// the final output location are host choices. The converter gets a copy of
// the bytes, a generated name and a closed set of typed arguments.
package office

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var Names = []string{"document_convert", "document_recalculate", "document_render"}

type request struct {
	op, input, ext, format, sheet, cellRange, renderer string
	pages                                              []int
	dpi                                                int
}

var family = map[string]string{
	"doc": "text", "docx": "text", "odt": "text",
	"xls": "spreadsheet", "xlsx": "spreadsheet", "ods": "spreadsheet",
	"ppt": "presentation", "pptx": "presentation", "odp": "presentation", "pdf": "pdf",
}
var outputs = map[string][]string{
	"text":         {"pdf", "docx", "odt", "txt"},
	"spreadsheet":  {"pdf", "xlsx", "ods", "csv"},
	"presentation": {"pdf", "pptx", "odp"},
}

func integer(value any) int {
	switch n := value.(type) {
	case float64:
		if n > 0 && n <= 1<<53-1 && float64(int(n)) == n {
			return int(n)
		}
	case int:
		return n
	}
	return 0
}
func parse(name string, args map[string]any) (request, string) {
	var r request
	r.op = strings.TrimPrefix(name, "document_")
	r.input, _ = args["input"].(string)
	if r.input == "" {
		return r, "input must be a string"
	}
	render := r.op == "render"
	recalc := r.op == "recalculate"
	for key, v := range args {
		if key == "input" {
			continue
		}
		switch key {
		case "pages", "range", "renderer", "dpi":
			if !render {
				return r, key + " applies only to document_render"
			}
		case "format":
			if render {
				return r, "format applies only to document_convert or document_recalculate"
			}
		case "sheet":
			if recalc {
				return r, "sheet applies only to document_render or document_convert"
			}
		default:
			return r, name + " does not accept " + key
		}
		if key != "pages" && key != "dpi" {
			if _, ok := v.(string); !ok {
				return r, key + " must be a string"
			}
		}
	}
	r.ext = strings.ToLower(strings.TrimPrefix(filepath.Ext(r.input), "."))
	f := family[r.ext]
	if recalc && f != "spreadsheet" {
		return r, fmt.Sprintf("cannot recalculate \"%s\": recalculate accepts xls, xlsx, or ods workbooks", r.input)
	}
	if f == "" || !render && f == "pdf" {
		accepted := "doc, docx, odt, xls, xlsx, ods, ppt, pptx, or odp"
		if render {
			accepted = "doc, docx, odt, xls, xlsx, ods, ppt, pptx, odp, or pdf"
		}
		return r, fmt.Sprintf("cannot %s \"%s\": %s accepts %s files", r.op, r.input, r.op, accepted)
	}
	r.format, _ = args["format"].(string)
	r.sheet, _ = args["sheet"].(string)
	r.cellRange, _ = args["range"].(string)
	r.renderer, _ = args["renderer"].(string)
	if !render {
		if recalc {
			if r.format != "xlsx" && r.format != "ods" {
				return r, "format must be xlsx or ods"
			}
		} else if !slices.Contains(outputs[f], r.format) {
			return r, fmt.Sprintf("cannot convert \"%s\" to %s: this file converts to %s", r.input, r.format, strings.Join(outputs[f], ", "))
		}
		if args["sheet"] != nil && r.format != "csv" {
			return r, "sheet applies only to CSV conversion"
		}
	} else {
		if raw, ok := args["pages"]; ok {
			if f == "spreadsheet" {
				return r, "pages does not apply to spreadsheets; select sheet and range instead"
			}
			pages, _ := raw.([]any)
			const issue = "pages must list distinct one-based page numbers"
			if len(pages) == 0 {
				return r, issue
			}
			seen := map[int]bool{}
			for _, p := range pages {
				page := integer(p)
				if page <= 0 || seen[page] {
					return r, issue
				}
				seen[page] = true
				r.pages = append(r.pages, page)
			}
		}
		if args["sheet"] != nil && f != "spreadsheet" {
			return r, "sheet applies only to spreadsheets"
		}
		if args["range"] != nil && args["sheet"] == nil {
			return r, "range requires sheet"
		}
		if raw, present := args["dpi"]; present {
			r.dpi = integer(raw)
			if r.dpi < 24 || r.dpi > 600 {
				return r, "dpi must be an integer from 24 to 600"
			}
		}
		if r.renderer == "poppler" && f != "pdf" {
			return r, "renderer poppler renders only pdf; omit renderer or choose libreoffice"
		}
		if r.renderer != "" && r.renderer != "poppler" && r.renderer != "libreoffice" {
			return r, "renderer must be poppler or libreoffice"
		}
	}
	if args["sheet"] != nil && strings.TrimSpace(r.sheet) == "" {
		return r, "sheet must be an exact worksheet name"
	}
	return r, ""
}
func (r request) options() []string {
	var args []string
	if r.sheet != "" {
		args = append(args, "--sheet="+r.sheet)
	}
	if r.cellRange != "" {
		args = append(args, "--range="+r.cellRange)
	}
	if r.dpi != 0 {
		args = append(args, "--dpi", strconv.Itoa(r.dpi))
	}
	if len(r.pages) != 0 {
		values := make([]string, len(r.pages))
		for i, n := range r.pages {
			values[i] = strconv.Itoa(n)
		}
		args = append(args, "--pages", strings.Join(values, ","))
	}
	return args
}
