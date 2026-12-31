package office

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
)

var pageCount = regexp.MustCompile(`(?m)^Pages:\s+(\d+)\s*$`)

func poppler(ctx context.Context, info, ppm, dir, input string, r request, bounds limits) (conversion, *problem) {
	result := conversion{DPI: r.dpi, renderer: "poppler"}
	if result.DPI == 0 {
		result.DPI = 144
	}
	data, issue := runCommand(ctx, dir, []string{info, input}, 65536)
	if issue != nil {
		return result, issue
	}
	n := pageCount.FindSubmatch(data)
	if n == nil {
		return result, invalidOutput
	}
	result.PageCount, _ = strconv.Atoi(string(n[1]))
	pages := slices.Clone(r.pages)
	if len(pages) == 0 {
		if result.PageCount > bounds.count {
			return result, tooLarge
		}
		for i := 1; i <= result.PageCount; i++ {
			pages = append(pages, i)
		}
	}
	if len(pages) > bounds.count {
		return result, tooLarge
	}
	slices.Sort(pages)
	remaining := bounds.bytes
	for _, page := range pages {
		if page > result.PageCount {
			return result, &problem{"OFFICE_INVALID_REQUEST", fmt.Sprintf("Selected page lies outside the %d-page document.", result.PageCount)}
		}
		index := strconv.Itoa(page)
		data, issue := runCommand(ctx, dir, []string{ppm, "-png", "-singlefile", "-f", index, "-l", index, "-r", strconv.Itoa(result.DPI), input}, remaining)
		if issue != nil {
			return result, issue
		}
		remaining -= len(data)
		result.Images = append(result.Images, image{Page: page, png: data})
	}
	return result, result.validate(bounds)
}
