package harness

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"strings"

	"dsh-lesson/internal/vips"

	webpencoder "github.com/gen2brain/webp"
	"golang.org/x/image/draw"
)

const (
	defaultImageTargetBytes = 2 << 20
	MaxRequestImageBytes    = 32 << 20
	requestMinShrink        = 1.1
	requestByteHeadroom     = 0.95
	requestWebPEffort       = 0
	maxVisionImageTokens    = 1024
	visionPatch             = 14
	visionCell              = 42
)

type RequestImagePolicy struct {
	PixelBudget int64
	TargetBytes int
}

var requestImageQualities = [...]int{85, 75, 60}

var requestResizeKernel = draw.Kernel{Support: 3, At: func(distance float64) float64 {
	if distance == 0 {
		return 1
	}
	x := math.Pi * distance
	return math.Sin(x) / x * (math.Sin(x/3) / (x / 3))
}}

func visionPad(size int) int { return (size + visionPatch - 1) / visionPatch * visionPatch }

func visionGridTokens(size ImageSize) int {
	rows := (size.Height + visionCell - 1) / visionCell
	columns := (size.Width + visionCell - 1) / visionCell
	return rows*(columns+1) + 2
}

func solveVisionGrid(size ImageSize) ImageSize {
	aspect := float64(size.Height) / float64(size.Width)
	columns := math.Sqrt((maxVisionImageTokens-2)/aspect+0.25) - 0.5
	rows := columns * aspect
	switch {
	case columns < 1:
		return ImageSize{Width: visionCell, Height: (maxVisionImageTokens - 2) / 2 * visionCell}
	case rows < 1:
		return ImageSize{Width: (maxVisionImageTokens - 3) * visionCell, Height: visionCell}
	}
	scale := math.Min(math.Floor(columns)*visionCell/float64(size.Width), math.Floor(rows)*visionCell/float64(size.Height))
	return ImageSize{Width: int(float64(size.Width)*scale/visionPatch) * visionPatch,
		Height: int(float64(size.Height)*scale/visionPatch) * visionPatch}
}

func requestLongEdge(size ImageSize, edge int) ImageSize {
	if edge >= max(size.Width, size.Height) {
		return size
	}
	if size.Width >= size.Height {
		return ImageSize{Width: edge, Height: max(1, int(math.Round(float64(edge)*float64(size.Height)/float64(size.Width))))}
	}
	return ImageSize{Width: max(1, int(math.Round(float64(edge)*float64(size.Width)/float64(size.Height)))), Height: edge}
}

func RequestImageDimensions(size ImageSize) ImageSize {
	grid := size
	if visionGridTokens(ImageSize{visionPad(size.Width), visionPad(size.Height)}) > maxVisionImageTokens {
		grid = solveVisionGrid(size)
	}
	edge := grid.Height
	if size.Width >= size.Height {
		edge = grid.Width
	}
	return requestLongEdge(size, min(4096, edge))
}

// Dimensions resolves the preview under the model's selected pixel policy.
func (policy RequestImagePolicy) Dimensions(size ImageSize) ImageSize {
	if policy.PixelBudget == 0 {
		return RequestImageDimensions(size)
	}
	target := imagePixelDimensions(size, policy.PixelBudget)
	if max(target.Width, target.Height) > 4096 {
		return requestLongEdge(size, 4096)
	}
	return target
}

func imagePixelDimensions(size ImageSize, maxPixels int64) ImageSize {
	if int64(size.Width)*int64(size.Height) <= maxPixels {
		return size
	}
	scale := math.Sqrt(float64(maxPixels) / (float64(size.Width) * float64(size.Height)))
	edge := max(1, int(float64(max(size.Width, size.Height))*scale))
	target := requestLongEdge(size, edge)
	for int64(target.Width)*int64(target.Height) > maxPixels && edge > 1 {
		edge--
		target = requestLongEdge(size, edge)
	}
	return target
}

func resizeVisionGrid(size ImageSize) ImageSize {
	if pixels := size.Width * size.Height; pixels < 544*544 {
		scale := math.Sqrt(float64(544*544) / float64(pixels))
		size = ImageSize{int(float64(size.Width) * scale), int(float64(size.Height) * scale)}
	}
	padded := ImageSize{visionPad(size.Width), visionPad(size.Height)}
	if visionGridTokens(padded) <= maxVisionImageTokens {
		return padded
	}
	return solveVisionGrid(size)
}

func VisionImageTokens(size ImageSize) int {
	current := resizeVisionGrid(size)
	for i := 1; i < 10; i++ {
		next := resizeVisionGrid(current)
		if next == current {
			return visionGridTokens(current)
		}
		current = next
	}
	// The solved grid is already bounded. Valid attachment dimensions converge before this.
	return visionGridTokens(current)
}

func ResolveImageRequestStore(store ImageStore) ImageStore {
	if store.dshLayout {
		return store
	}
	if store.Root != "" {
		root, err := filepath.EvalSymlinks(store.Root)
		if err == nil {
			absolute, _ := filepath.Abs(root)
			store.Root = absolute
			return store
		}
	}
	return ImageStore{}
}

func (store ImageStore) DisplayObjectPath(ref ImageRef) string {
	if store.Root == "" {
		return ""
	}
	path := store.objectPath(ref)
	if store.legacyRoot != "" {
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			legacy := ResolveImageRequestStore(ImageStore{Root: store.legacyRoot})
			if legacy.Root != "" {
				legacyPath := legacy.objectPath(ref)
				if info, err := os.Lstat(legacyPath); err == nil && info.Mode().IsRegular() {
					return legacyPath
				}
			}
		}
	}
	return path
}

func RequestImageText(path string, ref ImageRef, target ImageSize, vision, omitted bool) string {
	if !vision {
		return "[image omitted because this model accepts text only; attachment " + ref.ID[:15] + "]"
	}
	access := ""
	if path != "" {
		extension := strings.TrimPrefix(ref.MediaType, "image/")
		if extension == "jpeg" {
			extension = "jpg"
		}
		access = fmt.Sprintf(" Normalized copy (read-only; may be resized or re-encoded): %s (%dx%dpx, %s).",
			wireImageQuote(path), ref.Width, ref.Height, ref.MediaType) +
			" Source dimensions, format, and byte size may differ. Copy to a writable path ending in ." + extension + " before editing."
	}
	if omitted {
		if access == "" {
			access = " No local normalized image path is available; ask the user to attach it again if needed."
		}
		return "[image omitted to fit request image limits; " + attachmentIdentity(ref) + "." + access + "]"
	}
	if access == "" {
		access = " It may be resized or re-encoded; source dimensions, format, and byte size may differ."
	}
	return fmt.Sprintf("Image %s; request preview %dx%dpx.", attachmentIdentity(ref), target.Width, target.Height) + access
}

func requestImageHasAlpha(stored []byte, format string) bool {
	alpha := false
	switch format {
	case "png":
		visitImageChunks(stored[8:], false, func(kind string, chunk []byte) bool {
			alpha = kind == "tRNS" || kind == "IHDR" && len(chunk) >= 10 && (chunk[9] == 4 || chunk[9] == 6)
			return !alpha
		})
	case "webp":
		visitImageChunks(stored[12:], true, func(kind string, chunk []byte) bool {
			alpha = kind == "ALPH" || kind == "VP8X" && len(chunk) >= 1 && chunk[0]&0x10 != 0 ||
				kind == "VP8L" && len(chunk) >= 5 && chunk[4]&0x10 != 0
			return !alpha
		})
	}
	return alpha
}

func encodeImageLadder(ctx context.Context, raster *image.NRGBA, alpha bool, targetBytes int64) ([]byte, string, error) {
	mediaType := "image/jpeg"
	if alpha {
		mediaType = "image/webp"
	}
	var smallest []byte
	for _, quality := range requestImageQualities {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		var output bytes.Buffer
		var err error
		if alpha {
			err = webpencoder.Encode(&output, raster, webpencoder.Options{Quality: quality, Method: requestWebPEffort})
		} else {
			err = jpeg.Encode(&output, raster, &jpeg.Options{Quality: quality})
		}
		if err != nil {
			return nil, "", Code("invalid_model_request")
		}
		if int64(output.Len()) <= targetBytes {
			return output.Bytes(), mediaType, nil
		}
		if smallest == nil || output.Len() < len(smallest) {
			smallest = output.Bytes()
		}
	}
	return smallest, mediaType, nil
}

func projectRequestImage(ctx context.Context, ref ImageRef, key string, stored []byte, format string,
	target ImageSize, targetBytes int, alpha bool) (requestImage, error) {
	var raster image.Image
	for {
		if err := ctx.Err(); err != nil {
			return requestImage{}, err
		}
		imageSize := target
		encoded, err := vips.Render(ctx, stored, vips.Options{
			Format: format, SourceWidth: ref.Width, SourceHeight: ref.Height, Width: target.Width, Height: target.Height,
			TargetBytes: int64(targetBytes), Qualities: requestImageQualities, WebPEffort: requestWebPEffort,
		})
		smallest, mediaType := encoded.Data, encoded.MediaType
		switch {
		case err == nil:
			imageSize = ImageSize{encoded.Width, encoded.Height}
		case errors.Is(err, vips.ErrUnavailable):
			if raster == nil {
				raster, err = decodeImageRaster(stored, format)
				if err != nil {
					return requestImage{}, Code("attachment_corrupt")
				}
			}
			preview := image.NewNRGBA(image.Rect(0, 0, target.Width, target.Height))
			requestResizeKernel.Scale(preview, preview.Bounds(), raster, raster.Bounds(), draw.Src, nil)
			smallest, mediaType, err = encodeImageLadder(ctx, preview, alpha, int64(targetBytes))
			if err != nil {
				return requestImage{}, err
			}
		default:
			if ctx.Err() != nil {
				return requestImage{}, ctx.Err()
			}
			return requestImage{}, Code("invalid_model_request")
		}
		if err := ctx.Err(); err != nil {
			return requestImage{}, err
		}
		if len(smallest) <= MaxRequestImageBytes {
			return makeRequestImage(ref, key, imageSize, mediaType, smallest), nil
		}
		edge := max(target.Width, target.Height)
		if edge == 1 {
			return requestImage{}, Code("invalid_model_request")
		}
		divisor := math.Max(requestMinShrink, math.Sqrt(float64(len(smallest))/(requestByteHeadroom*MaxRequestImageBytes)))
		target = requestLongEdge(ref.ImageSize, max(1, min(edge-1, int(float64(edge)/divisor))))
	}
}
