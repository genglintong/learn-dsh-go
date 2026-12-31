package harness

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unicode/utf16"

	"dsh-lesson/internal/vips"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
)

const (
	MaxImageUpload  = 50 << 20
	MaxUploadImages = 20
	MaxImageBatch   = 200 << 20
	maxRasterSide   = 0x7fffffff
	maxRefBytes     = 1<<53 - 1

	ImageSourcePixelsExceeded    = Code("Image exceeds the configured decoded-pixel limit.")
	ImageSourceDimensionExceeded = Code("Image exceeds the configured per-side pixel limit.")
)

var imageIDPattern = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)

type ImageSize struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type ImageIntakePolicy struct {
	MaxPixels, MaxDimension                     int64
	NormalizedMaxPixels, NormalizedMaxDimension int64
	NormalizedTargetBytes                       int64
}

func DefaultImageIntakePolicy() ImageIntakePolicy {
	return ImageIntakePolicy{
		MaxPixels: 64_000_000, MaxDimension: 65535,
		NormalizedMaxPixels: 2048 * 2048, NormalizedMaxDimension: 8192, NormalizedTargetBytes: 4 << 20,
	}
}

type ImageRef struct {
	ID        string `json:"attachmentId"`
	MediaType string `json:"mediaType"`
	Bytes     int    `json:"bytes"`
	ImageSize
	Name               string     `json:"name,omitempty"`
	OriginalDimensions *ImageSize `json:"originalDimensions,omitempty"`
}

type UserBlock struct {
	Type       string                     `json:"type"`
	Text       *string                    `json:"text,omitempty"`
	Attachment *ImageRef                  `json:"attachment,omitempty"`
	Extra      map[string]json.RawMessage `json:"-"`
}

func (block *UserBlock) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	var next UserBlock
	var kind *string
	if err := json.Unmarshal(fields["type"], &kind); err != nil || kind == nil {
		return Code("invalid_content_block")
	}
	next.Type = *kind
	delete(fields, "type")
	switch next.Type {
	case "text":
		if err := json.Unmarshal(fields["text"], &next.Text); err != nil {
			return err
		}
		delete(fields, "text")
	case "image":
		if err := json.Unmarshal(fields["attachment"], &next.Attachment); err != nil {
			return err
		}
		delete(fields, "attachment")
	}
	if len(fields) != 0 {
		next.Extra = fields
	}
	*block = next
	return nil
}

func (block UserBlock) MarshalJSON() ([]byte, error) {
	type wire UserBlock
	if len(block.Extra) == 0 {
		return json.Marshal(wire(block))
	}
	fields := make(map[string]any, len(block.Extra)+2)
	for name, value := range block.Extra {
		fields[name] = value
	}
	fields["type"] = block.Type
	if block.Text != nil {
		fields["text"] = block.Text
	}
	if block.Attachment != nil {
		fields["attachment"] = block.Attachment
	}
	return json.Marshal(fields)
}

// UserContentText also distinguishes invalid blocks from an image-only prompt.
func UserContentText(blocks []UserBlock) (text string, hasImage, valid bool) {
	var result strings.Builder
	for _, block := range blocks {
		if len(block.Extra) != 0 {
			return "", false, false
		}
		switch {
		case block.Type == "text" && block.Text != nil && block.Attachment == nil:
			result.WriteString(*block.Text)
		case block.Type == "image" && block.Text == nil && block.Attachment != nil && block.Attachment.Valid():
			hasImage = true
		default:
			return "", false, false
		}
	}
	text = result.String()
	return text, hasImage, hasImage || strings.TrimSpace(text) != ""
}

type PreparedImage struct {
	Ref  ImageRef
	data []byte
}

type ImageStore struct {
	Root       string
	dshLayout  bool
	legacyRoot string
}

func NewDSHImageStore(root, legacyRoot string) ImageStore {
	return ImageStore{Root: root, dshLayout: true, legacyRoot: legacyRoot}
}

func SupportedImageType(value string) bool {
	switch value {
	case "image/png", "image/jpeg", "image/webp", "image/gif":
		return true
	default:
		return false
	}
}

func (ref ImageRef) Valid() bool {
	return imageIDPattern.MatchString(ref.ID) && SupportedImageType(ref.MediaType) && ref.MediaType != "image/gif" &&
		ref.Bytes > 0 && int64(ref.Bytes) <= maxRefBytes &&
		validReferenceDimensions(ref.ImageSize) && ref.Name == imageDisplayName(ref.Name) &&
		(ref.OriginalDimensions == nil || validReferenceDimensions(*ref.OriginalDimensions) &&
			ref.OriginalDimensions.Width >= ref.Width && ref.OriginalDimensions.Height >= ref.Height &&
			*ref.OriginalDimensions != ref.ImageSize)
}

func validReferenceDimensions(size ImageSize) bool {
	return size.Width > 0 && size.Height > 0 && size.Width <= maxRasterSide && size.Height <= maxRasterSide
}

func imageDisplayName(value string) string {
	value = value[strings.LastIndexAny(value, "/\\")+1:]
	value = strings.TrimSpace(strings.Map(func(char rune) rune {
		if char <= 0x1f || char == 0x7f {
			return -1
		}
		return char
	}, value))
	units := utf16.Encode([]rune(value))
	if len(units) > 255 {
		if units[254] >= 0xd800 && units[254] <= 0xdbff {
			units = units[:254]
		} else {
			units = units[:255]
		}
		value = strings.TrimSpace(string(utf16.Decode(units)))
	}
	return value
}

func DecodeImageUpload(value string) ([]byte, error) {
	if len(value) == 0 || len(value)%4 != 0 || strings.ContainsAny(value, "\r\n") {
		return nil, Code("Image upload is not canonical base64.")
	}
	data, err := base64.StdEncoding.Strict().DecodeString(value)
	if err != nil {
		return nil, Code("Image upload is not canonical base64.")
	}
	return data, nil
}

func decodeImageConfig(data []byte) (image.Config, string, error) {
	if bytes.HasPrefix(data, []byte("RIFF")) && len(data) >= 12 && string(data[8:12]) == "WEBP" {
		config, err := webp.DecodeConfig(bytes.NewReader(data))
		return config, "webp", err
	}
	return image.DecodeConfig(bytes.NewReader(data))
}

func decodeImageRaster(data []byte, format string) (image.Image, error) {
	if format == "webp" {
		return webp.Decode(bytes.NewReader(data))
	}
	raster, _, err := image.Decode(bytes.NewReader(data))
	return raster, err
}

func isAnimatedWebP(data []byte) bool {
	return len(data) >= 30 && string(data[12:16]) == "VP8X" &&
		binary.LittleEndian.Uint32(data[16:20]) == 10 && data[20]&0x02 != 0
}

func PrepareImage(data []byte, mediaType, name string, policy ImageIntakePolicy) (PreparedImage, error) {
	cfg, format, err := decodeImageConfig(data)
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return PreparedImage{}, Code("invalid_image")
	}
	if int64(cfg.Width) > policy.MaxPixels/int64(cfg.Height) {
		return PreparedImage{}, ImageSourcePixelsExceeded
	}
	if int64(max(cfg.Width, cfg.Height)) > policy.MaxDimension {
		return PreparedImage{}, ImageSourceDimensionExceeded
	}
	var raster image.Image
	if format == "webp" && isAnimatedWebP(data) {
		err = vips.ValidateWebP(data)
	} else {
		raster, err = decodeImageRaster(data, format)
	}
	if err != nil {
		return PreparedImage{}, Code("invalid_image")
	}
	if "image/"+format != mediaType {
		return PreparedImage{}, Code("Declared image type does not match its bytes.")
	}
	width, height := cfg.Width, cfg.Height
	orientation := imageOrientation(data, format)
	if orientation >= 5 {
		width, height = height, width
	}
	ref := ImageRef{MediaType: mediaType, ImageSize: ImageSize{width, height}, Name: imageDisplayName(name)}
	if raster == nil || orientation > 1 || !cleanRaster(data, format, raster) || int64(len(data)) > policy.NormalizedTargetBytes ||
		int64(width) > policy.NormalizedMaxPixels/int64(height) || int64(max(width, height)) > policy.NormalizedMaxDimension {
		alpha := requestImageHasAlpha(data, format)
		if format == "gif" {
			withOpacity, ok := raster.(interface{ Opaque() bool })
			alpha = ok && !withOpacity.Opaque()
		}
		data, ref.MediaType, ref.ImageSize, err = normalizeRaster(data, format, raster, orientation, ref.ImageSize, alpha, policy)
		if err != nil {
			return PreparedImage{}, err
		}
		if ref.Width != width || ref.Height != height {
			ref.OriginalDimensions = &ImageSize{width, height}
		}
	}
	ref.Bytes, ref.ID = len(data), imageDigest(data)
	return PreparedImage{Ref: ref, data: data}, nil
}

// Pass through the ordinary static 8-bit raster formats only when they do not
// carry metadata. Re-encoding strips metadata and bounds the decoded surface.
func cleanRaster(data []byte, format string, raster image.Image) bool {
	switch format {
	case "png":
		return len(data) >= 33 && data[24] == 8 && data[25] != 0 && data[25] != 4 &&
			cleanImageChunks(data[8:], false, "IHDR", "IDAT", "IEND", "PLTE", "tRNS", "pHYs", "gAMA", "sRGB", "cHRM")
	case "jpeg":
		if _, color := raster.(*image.YCbCr); !color {
			return false
		}
		return cleanJPEG(data)
	case "webp":
		return len(data) >= 12 && int(binary.LittleEndian.Uint32(data[4:])) == len(data)-8 &&
			cleanImageChunks(data[12:], true, "VP8 ", "VP8L", "VP8X", "ALPH")
	default:
		return false
	}
}

func visitImageChunks(data []byte, riff bool, visit func(string, []byte) bool) bool {
	for len(data) != 0 {
		if len(data) < 8 {
			return false
		}
		length, kind, overhead := int(binary.BigEndian.Uint32(data[:4])), string(data[4:8]), 12
		if riff {
			length, kind, overhead = int(binary.LittleEndian.Uint32(data[4:8])), string(data[:4]), 8
			overhead += length & 1
		}
		if length < 0 || length > len(data)-overhead || !visit(kind, data[8:8+length]) {
			return false
		}
		data = data[length+overhead:]
	}
	return true
}

func cleanImageChunks(data []byte, riff bool, allowed ...string) bool {
	return visitImageChunks(data, riff, func(kind string, chunk []byte) bool {
		// Resolution and fixed color fields alone do not count as the
		// retained metadata detected by the DSH attachment provider.
		if !riff {
			switch kind {
			case "pHYs":
				return len(chunk) == 9 && chunk[8] <= 1
			case "gAMA":
				return len(chunk) == 4 && binary.BigEndian.Uint32(chunk) != 0
			case "sRGB":
				return len(chunk) == 1 && chunk[0] <= 3
			case "cHRM":
				return len(chunk) == 32
			}
		}
		if riff && kind == "VP8X" && (len(chunk) != 10 || chunk[0]&^0x10 != 0) {
			return false
		}
		for _, value := range allowed {
			if value == kind {
				return true
			}
		}
		return false
	})
}

func visitJPEGSegments(data []byte, visit func(byte, []byte) bool) bool {
	scan := false
	for offset := 2; offset < len(data); {
		if scan {
			next := bytes.IndexByte(data[offset:], 0xff)
			if next < 0 {
				return false
			}
			offset += next
		}
		if data[offset] != 0xff {
			return false
		}
		for offset < len(data) && data[offset] == 0xff {
			offset++
		}
		if offset == len(data) {
			return false
		}
		marker := data[offset]
		offset++
		if scan && (marker == 0 || marker >= 0xd0 && marker <= 0xd7) {
			continue
		}
		if marker == 0xd9 {
			return offset == len(data)
		}
		if len(data)-offset < 2 {
			return false
		}
		length := int(binary.BigEndian.Uint16(data[offset:]))
		if length < 2 || length > len(data)-offset || !visit(marker, data[offset+2:offset+length]) {
			return false
		}
		offset += length
		scan = marker == 0xda
	}
	return false
}

func cleanJPEG(data []byte) bool {
	return visitJPEGSegments(data, func(marker byte, segment []byte) bool {
		return marker != 0xfe && (marker < 0xe1 || marker > 0xef) &&
			(marker != 0xe0 || len(segment) == 14 && bytes.HasPrefix(segment, []byte("JFIF\x00")))
	})
}

func imageOrientation(data []byte, format string) int {
	orientation := 1
	readEXIF := func(chunk []byte) bool {
		orientation = tiffOrientation(chunk)
		return orientation == 1
	}
	switch format {
	case "jpeg":
		visitJPEGSegments(data, func(marker byte, segment []byte) bool {
			return marker != 0xe1 || !bytes.HasPrefix(segment, []byte("Exif\x00\x00")) || readEXIF(segment)
		})
	case "png":
		visitImageChunks(data[8:], false, func(name string, chunk []byte) bool {
			return name != "eXIf" || readEXIF(chunk)
		})
	case "webp":
		visitImageChunks(data[12:], true, func(name string, chunk []byte) bool {
			return name != "EXIF" || readEXIF(chunk)
		})
	}
	return orientation
}

func tiffOrientation(data []byte) int {
	data = bytes.TrimPrefix(data, []byte("Exif\x00\x00"))
	if len(data) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	directory := int(order.Uint32(data[4:]))
	if order.Uint16(data[2:]) != 42 || directory < 8 || directory > len(data)-2 {
		return 1
	}
	entries := int(order.Uint16(data[directory:]))
	data = data[directory+2:]
	if entries > len(data)/12 {
		return 1
	}
	for index := 0; index < entries; index++ {
		entry := data[index*12:]
		if order.Uint16(entry) == 0x0112 && order.Uint16(entry[2:]) == 3 && order.Uint32(entry[4:]) == 1 {
			if value := order.Uint16(entry[8:]); value >= 1 && value <= 8 {
				return int(value)
			}
		}
	}
	return 1
}

func orientRaster(source *image.NRGBA, orientation int) *image.NRGBA {
	if orientation == 1 {
		return source
	}
	width, height := source.Rect.Dx(), source.Rect.Dy()
	outputWidth, outputHeight := width, height
	if orientation >= 5 {
		outputWidth, outputHeight = height, width
	}
	result := image.NewNRGBA(image.Rect(0, 0, outputWidth, outputHeight))
	for y := 0; y < outputHeight; y++ {
		for x := 0; x < outputWidth; x++ {
			var sourceX, sourceY int
			switch orientation {
			case 2:
				sourceX, sourceY = width-1-x, y
			case 3:
				sourceX, sourceY = width-1-x, height-1-y
			case 4:
				sourceX, sourceY = x, height-1-y
			case 5:
				sourceX, sourceY = y, x
			case 6:
				sourceX, sourceY = y, height-1-x
			case 7:
				sourceX, sourceY = width-1-y, height-1-x
			case 8:
				sourceX, sourceY = width-1-y, x
			}
			result.SetNRGBA(x, y, source.NRGBAAt(sourceX, sourceY))
		}
	}
	return result
}

func normalizeRaster(data []byte, format string, raster image.Image, orientation int, source ImageSize, alpha bool,
	policy ImageIntakePolicy) ([]byte, string, ImageSize, error) {
	target := imagePixelDimensions(source, policy.NormalizedMaxPixels)
	if edge := max(target.Width, target.Height); int64(edge) > policy.NormalizedMaxDimension {
		scale := float64(policy.NormalizedMaxDimension) / float64(edge)
		target = ImageSize{max(1, int(float64(target.Width)*scale)), max(1, int(float64(target.Height)*scale))}
	}
	encodedImage, err := vips.Render(context.Background(), data, vips.Options{
		Format: format, SourceWidth: source.Width, SourceHeight: source.Height,
		Width: target.Width, Height: target.Height, Orientation: orientation, FitInside: true,
		TargetBytes: policy.NormalizedTargetBytes, Qualities: requestImageQualities, WebPEffort: requestWebPEffort,
	})
	if err == nil {
		return encodedImage.Data, encodedImage.MediaType, ImageSize{encodedImage.Width, encodedImage.Height}, nil
	}
	if !errors.Is(err, vips.ErrUnavailable) || raster == nil {
		return nil, "", ImageSize{}, Code("invalid_image")
	}
	// Mirror an inside resize: rounding either bound must not stretch the source.
	fit := min(float64(target.Width)/float64(source.Width), float64(target.Height)/float64(source.Height))
	size := ImageSize{max(1, int(math.Round(float64(source.Width)*fit))), max(1, int(math.Round(float64(source.Height)*fit)))}
	outputSize := size
	if orientation >= 5 {
		outputSize.Width, outputSize.Height = outputSize.Height, outputSize.Width
	}
	bounds := raster.Bounds()
	output := image.NewNRGBA(image.Rect(0, 0, outputSize.Width, outputSize.Height))
	draw.ApproxBiLinear.Scale(output, output.Bounds(), raster, bounds, draw.Src, nil)
	encoded, media, err := encodeImageLadder(context.Background(), orientRaster(output, orientation), alpha, policy.NormalizedTargetBytes)
	if err != nil {
		return nil, "", ImageSize{}, Code("invalid_image")
	}
	return encoded, media, size, nil
}

func imageDigest(data []byte) string {
	digest := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(digest[:])
}

func (store ImageStore) objectPath(ref ImageRef) string {
	return store.imagePath("objects", strings.TrimPrefix(ref.ID, "sha256:"))
}

func (store ImageStore) imageDirectoryParts(category string) []string {
	if !store.dshLayout {
		return []string{".attachments", "v1", category}
	}
	if category == "objects" {
		return []string{"attachments", "v1", category}
	}
	return []string{"cache", "attachments", category}
}

func (store ImageStore) imagePath(category, key string) string {
	base := filepath.Join(store.imageDirectoryParts(category)...)
	return filepath.Join(store.Root, base, key[:2], key)
}

func (store ImageStore) checkImageDirectory(category, prefix string, create bool) error {
	current := store.Root
	if create {
		if err := os.MkdirAll(current, 0700); err != nil {
			return Code("attachment_io")
		}
	}
	for _, part := range append(store.imageDirectoryParts(category), prefix) {
		current = filepath.Join(current, part)
		if create {
			if err := os.Mkdir(current, 0700); err != nil && !errors.Is(err, os.ErrExist) {
				return Code("attachment_io")
			}
		}
		entry, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			return Code("attachment_missing")
		}
		if err != nil || !entry.IsDir() {
			return Code("attachment_corrupt")
		}
	}
	return nil
}

func (store ImageStore) Read(ref ImageRef) ([]byte, error) {
	if store.Root == "" || !ref.Valid() {
		return nil, Code("invalid_attachment_ref")
	}
	if err := store.checkImageDirectory("objects", ref.ID[7:9], false); err != nil {
		return nil, err
	}
	path := store.objectPath(ref)
	expected, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, Code("attachment_missing")
	}
	if err != nil || !expected.Mode().IsRegular() || expected.Size() != int64(ref.Bytes) {
		return nil, Code("attachment_corrupt")
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, Code("attachment_corrupt")
	}
	defer file.Close()
	actual, err := file.Stat()
	if err != nil || !os.SameFile(expected, actual) {
		return nil, Code("attachment_corrupt")
	}
	data, err := io.ReadAll(io.LimitReader(file, int64(ref.Bytes)+1))
	if err != nil || len(data) != ref.Bytes || imageDigest(data) != ref.ID {
		return nil, Code("attachment_corrupt")
	}
	cfg, format, err := decodeImageConfig(data)
	if err != nil || cfg.Width != ref.Width || cfg.Height != ref.Height || "image/"+format != ref.MediaType {
		return nil, Code("attachment_corrupt")
	}
	return data, nil
}

func (store ImageStore) readSource(ref ImageRef) ([]byte, ImageStore, error) {
	data, err := store.Read(ref)
	if err != Code("attachment_missing") || store.legacyRoot == "" {
		return data, store, err
	}
	legacy := ImageStore{Root: store.legacyRoot}
	data, err = legacy.Read(ref)
	return data, legacy, err
}

func (store ImageStore) Publish(image PreparedImage) error {
	if store.Root == "" || !image.Ref.Valid() || imageDigest(image.data) != image.Ref.ID {
		return Code("invalid_attachment_ref")
	}
	path := store.objectPath(image.Ref)
	dir := filepath.Dir(path)
	if err := store.checkImageDirectory("objects", image.Ref.ID[7:9], true); err != nil {
		return err
	}
	temp, err := os.CreateTemp(dir, ".staged-*")
	if err != nil {
		return Code("attachment_io")
	}
	defer os.Remove(temp.Name())
	_, writeErr := temp.Write(image.data)
	modeErr := temp.Chmod(0400)
	syncErr := temp.Sync()
	closeErr := temp.Close()
	if writeErr != nil || modeErr != nil || syncErr != nil || closeErr != nil {
		return Code("attachment_io")
	}
	if err := os.Link(temp.Name(), path); err != nil {
		if !errors.Is(err, os.ErrExist) {
			return Code("attachment_io")
		}
		if _, err := store.Read(image.Ref); err != nil {
			return err
		}
	}
	if runtime.GOOS != "windows" {
		root := filepath.Clean(store.Root)
		for current := dir; ; current = filepath.Dir(current) {
			handle, err := os.Open(current)
			if err != nil {
				return Code("attachment_io")
			}
			syncErr := handle.Sync()
			closeErr := handle.Close()
			if syncErr != nil || closeErr != nil {
				return Code("attachment_io")
			}
			if current == root {
				break
			}
		}
	}
	return nil
}
