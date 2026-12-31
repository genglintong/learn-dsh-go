package harness

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

func SDKAcceptsImages(model, visionModels string) bool {
	return model == "deepseek-flash" || slices.ContainsFunc(strings.Split(visionModels, ","), func(candidate string) bool {
		return strings.TrimSpace(candidate) == model
	})
}

func ReadImageTool(store ImageStore, model string, vision bool, byteLimit int64, policy ImageIntakePolicy, cwd func() string) Tool {
	return Tool{
		Definition: definition("read_image", "Read a PNG/JPEG/WebP/GIF file and return the image itself. "+
			"Large images are downscaled automatically; do not install image libraries or create thumbnails to inspect an image.",
			map[string]any{"file_path": map[string]any{
				"type": "string", "description": "Path to the image file, resolved by the filesystem backend.",
			}}, "file_path"),
		ConcurrencySafe: readOnlyTool,
		RunContent: func(ctx context.Context, args map[string]any) ToolOutput {
			requested, ok := args["file_path"].(string)
			if !ok || len(args) != 1 || strings.TrimSpace(requested) == "" || strings.ContainsRune(requested, 0) {
				return imageToolError("ToolArgsError", "INVALID_ARGS", "invalid arguments: file_path must be a non-empty string")
			}
			return readImageTool(ctx, store, cwd, model, vision, requested, byteLimit, policy)
		},
	}
}

func imageToolError(name string, code Code, reason string) ToolOutput {
	return ToolOutput{Text: "Error: " + reason, Code: code, ErrorName: name}
}

func imageToolFailure(path, name string, code Code, reason string) ToolOutput {
	return imageToolError(name, code, fmt.Sprintf("cannot read \"%s\": %s", path, reason))
}

func readImageTool(ctx context.Context, store ImageStore, cwd func() string, model string, vision bool, requested string, byteLimit int64,
	policy ImageIntakePolicy) ToolOutput {
	extension := strings.ToLower(filepath.Ext(requested))
	if strings.EqualFold(filepath.Base(requested), extension) {
		extension = "" // A leading dot by itself does not declare a format.
	}
	media := ""
	switch extension {
	case ".jpg", ".jpeg":
		media = "image/jpeg"
	case ".gif", ".png", ".webp":
		media = "image/" + extension[1:]
	case "":
	default:
		return imageToolFailure(requested, "ImageInputError", "IMAGE_UNSUPPORTED_FORMAT",
			"the "+extension+" extension does not declare a supported image format; read_image accepts PNG/JPEG/WebP/GIF files, including extension-less files in those formats")
	}
	if !vision {
		reason := fmt.Sprintf("cannot read \"%s\" as an image: model \"%s\" does not declare image input; switch to an image-capable model to read images", requested, model)
		return imageToolError("ImageInputError", "MODEL_DOES_NOT_SUPPORT_IMAGES", reason)
	}
	if ctx.Err() != nil {
		return imageToolError("AbortError", ToolAborted, "tool call aborted")
	}
	path := requested
	if path == "~" || strings.HasPrefix(path, "~/") || runtime.GOOS == "windows" && strings.HasPrefix(path, `~\`) {
		home, err := os.UserHomeDir()
		if err == nil {
			path = home + path[1:]
		}
	}
	if !filepath.IsAbs(path) {
		base := cwd()
		if runtime.GOOS == "windows" {
			path = filepath.Join(base, path)
		} else {
			path = base + string(os.PathSeparator) + path
		}
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return imageFSFailure(filepath.Clean(path), err)
	}
	info, err := os.Lstat(resolved)
	if err != nil {
		return imageFSFailure(resolved, err)
	}
	if !info.Mode().IsRegular() {
		return imageToolFailure(resolved, "FsError", "FS_NOT_REGULAR_FILE", "not a regular file")
	}
	if info.Size() > byteLimit {
		return imageToolFailure(resolved, "FsError", "FS_TOO_LARGE", fmt.Sprintf("%d bytes exceeds the %d-byte limit", info.Size(), byteLimit))
	}
	file, err := openImageSource(resolved)
	if err != nil {
		return imageFSFailure(resolved, err)
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return imageToolFailure(resolved, "FsError", "FS_READ_FAILED", "file changed before read")
	}
	data, err := io.ReadAll(io.LimitReader(file, byteLimit+1))
	if err != nil {
		return imageFSFailure(resolved, err)
	}
	if int64(len(data)) > byteLimit {
		return imageToolFailure(resolved, "FsError", "FS_TOO_LARGE", fmt.Sprintf("content exceeds the %d-byte limit", byteLimit))
	}
	if ctx.Err() != nil {
		return imageToolError("AbortError", ToolAborted, "tool call aborted")
	}
	if media == "" {
		media = http.DetectContentType(data)
		if !SupportedImageType(media) {
			return imageToolFailure(resolved, "ImageInputError", "IMAGE_UNSUPPORTED_FORMAT",
				"the file content is not a supported image format; read_image accepts PNG/JPEG/WebP/GIF")
		}
	}
	prepared, err := PrepareImage(data, media, filepath.Base(resolved), policy)
	if err != nil {
		switch err {
		case Code("Declared image type does not match its bytes."):
			return imageToolFailure(resolved, "AttachmentError", "IMAGE_TYPE_MISMATCH", "the "+extension+" extension declares "+
				media+", but the bytes use a different image format; rename the file to match its actual format if it is PNG/JPEG/WebP/GIF, or convert it to one of those formats")
		case ImageSourcePixelsExceeded:
			return imageToolFailure(resolved, "AttachmentError", "IMAGE_TOO_MANY_PIXELS",
				fmt.Sprintf("the image exceeds the %d-pixel decoded-size limit; downscale the image and read the smaller copy", policy.MaxPixels))
		case ImageSourceDimensionExceeded:
			return imageToolFailure(resolved, "AttachmentError", "IMAGE_DIMENSION_TOO_LARGE",
				fmt.Sprintf("at least one image side exceeds the %dpx limit; downscale the image and read the smaller copy", policy.MaxDimension))
		default:
			return imageToolFailure(resolved, "AttachmentError", "INVALID_IMAGE",
				"the bytes do not decode as a supported PNG/JPEG/WebP/GIF image; the file may be truncated or corrupt")
		}
	}
	if ctx.Err() != nil {
		return imageToolError("AbortError", ToolAborted, "tool call aborted")
	}
	if err := store.Publish(prepared); err != nil {
		return imageToolError("AttachmentError", "ATTACHMENT_WRITE_FAILED", "Stored attachment failed.")
	}
	ref := prepared.Ref
	text := imageReadEnvelope(resolved, ref)
	return ToolOutput{Text: text, Path: resolved, Blocks: []UserBlock{{Type: "text", Text: &text}, {Type: "image", Attachment: &ref}}}
}

func imageFSFailure(path string, err error) ToolOutput {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return imageToolFailure(path, "FsError", "FS_NOT_FOUND", "not found")
	case errors.Is(err, os.ErrPermission):
		return imageToolFailure(path, "FsError", "FS_PERMISSION_DENIED", "permission denied")
	default:
		return imageToolFailure(path, "FsError", "FS_READ_FAILED", "file could not be read")
	}
}

func imageReadEnvelope(path string, ref ImageRef) string {
	scaled := ""
	if original := ref.OriginalDimensions; original != nil {
		x := fmt.Sprintf("%.2f", float64(original.Width)/float64(ref.Width))
		y := fmt.Sprintf("%.2f", float64(original.Height)/float64(ref.Height))
		advice := "multiply coordinates by " + x
		if x != y {
			advice = "multiply x coordinates by " + x + " and y coordinates by " + y
		}
		scaled = fmt.Sprintf(" (downscaled from %dx%d px; %s to locate features in the original file)", original.Width, original.Height, advice)
	}
	return fmt.Sprintf("<path>%s</path>\n<type>image</type>\n<content>\n%s image, %dx%d px, %d bytes%s\n</content>",
		path, ref.MediaType, ref.Width, ref.Height, ref.Bytes, scaled)
}
