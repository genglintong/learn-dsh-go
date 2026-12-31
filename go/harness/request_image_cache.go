package harness

import (
	"context"
	"encoding/json"
	"errors"
	"image/color"
	"io"
	"os"
	"path/filepath"
	"strings"

	"dsh-lesson/internal/filelock"
)

func makeRequestImage(ref ImageRef, key string, size ImageSize, mediaType string, data []byte) requestImage {
	version := imageVersion{MediaType: mediaType, Bytes: len(data), ImageSize: size}
	return requestImage{ref: ref, key: key, version: version, data: data}
}

func requestVariantKey(ref ImageRef, target ImageSize, targetBytes int) string {
	// Keep the field order used by DSH's JSON.stringify when hashing this policy.
	var descriptor struct {
		Version    string `json:"transformVersion"`
		Attachment string `json:"attachmentId"`
		Width      int    `json:"targetWidth"`
		Height     int    `json:"targetHeight"`
		Limit      int    `json:"maxImageBytes"`
		Preferred  int    `json:"imageTargetBytes"`
		Resize     struct {
			MinShrink    float64 `json:"minShrinkFactor"`
			ByteHeadroom float64 `json:"byteHeadroom"`
		} `json:"resize"`
		Encoding struct {
			WebPQualities [3]int    `json:"webpQualities"`
			WebPEffort    int       `json:"webpEffort"`
			JPEGQualities [3]int    `json:"jpegQualities"`
			Order         [2]string `json:"order"`
			Colourspace   string    `json:"colourspace"`
		} `json:"encoding"`
	}
	descriptor.Version, descriptor.Attachment = "request-image-v7", ref.ID
	descriptor.Width, descriptor.Height = target.Width, target.Height
	descriptor.Limit, descriptor.Preferred = MaxRequestImageBytes, targetBytes
	descriptor.Resize.MinShrink, descriptor.Resize.ByteHeadroom = requestMinShrink, requestByteHeadroom
	descriptor.Encoding.WebPQualities, descriptor.Encoding.JPEGQualities = requestImageQualities, requestImageQualities
	descriptor.Encoding.WebPEffort = requestWebPEffort
	descriptor.Encoding.Order = [2]string{"alpha:webp", "opaque:jpeg"}
	descriptor.Encoding.Colourspace = "srgb"
	data, _ := json.Marshal(descriptor)
	return strings.TrimPrefix(imageDigest(data), "sha256:")
}

func readRequestVariant(path string, ref ImageRef, key string, target ImageSize, expectedAlpha bool) (requestImage, bool) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > MaxRequestImageBytes {
		return requestImage{}, false
	}
	file, err := os.Open(path)
	if err != nil {
		return requestImage{}, false
	}
	defer file.Close()
	current, err := file.Stat()
	if err != nil || !os.SameFile(info, current) {
		return requestImage{}, false
	}
	data, err := io.ReadAll(io.LimitReader(file, info.Size()+1))
	if err != nil || int64(len(data)) != info.Size() {
		return requestImage{}, false
	}
	config, format, err := decodeImageConfig(data)
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > target.Width || config.Height > target.Height {
		return requestImage{}, false
	}
	if format != "jpeg" && format != "webp" && (format != "png" || len(data) < 25 || data[24] > 8) {
		return requestImage{}, false
	}
	switch config.ColorModel {
	case color.CMYKModel, color.GrayModel, color.Gray16Model:
		return requestImage{}, false
	}
	alpha := requestImageHasAlpha(data, format)
	if alpha != expectedAlpha && !(expectedAlpha && format == "webp") {
		return requestImage{}, false
	}
	size := ImageSize{Width: config.Width, Height: config.Height}
	return makeRequestImage(ref, key, size, "image/"+format, data), true
}

func writeRequestVariant(ctx context.Context, path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, writeErr := tmp.Write(data)
	if err := errors.Join(writeErr, tmp.Sync(), tmp.Close(), ctx.Err()); err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	return syncFileIndexDirectory(path)
}

func (store ImageStore) readRequestImage(ctx context.Context, ref ImageRef, policy RequestImagePolicy) (requestImage, error) {
	stored, store, err := store.readSource(ref)
	if err != nil {
		return requestImage{}, err
	}
	var sourcePath string
	if display := ResolveImageRequestStore(store); display.Root != "" {
		sourcePath = display.objectPath(ref)
	}
	if err := ctx.Err(); err != nil {
		return requestImage{}, err
	}
	target := policy.Dimensions(ref.ImageSize)
	targetBytes := policy.TargetBytes
	if targetBytes == 0 {
		targetBytes = defaultImageTargetBytes
	}
	key := requestVariantKey(ref, target, targetBytes)
	if target == ref.ImageSize && len(stored) <= targetBytes {
		image := makeRequestImage(ref, key, target, ref.MediaType, stored)
		image.sourcePath = sourcePath
		return image, nil
	}
	format := strings.TrimPrefix(ref.MediaType, "image/")
	alpha := requestImageHasAlpha(stored, format)
	path := store.imagePath("request-images", key)
	if err := store.checkImageDirectory("request-images", key[:2], false); err == nil {
		if cached, found := readRequestVariant(path, ref, key, target, alpha); found {
			cached.sourcePath = sourcePath
			return cached, ctx.Err()
		}
	} else if err != Code("attachment_missing") {
		return requestImage{}, Code("attachment_io")
	}
	if err := store.checkImageDirectory("request-images", key[:2], true); err != nil {
		return requestImage{}, Code("attachment_io")
	}
	lock, err := filelock.Wait(ctx, path+".lock")
	if err != nil {
		if ctx.Err() != nil {
			return requestImage{}, ctx.Err()
		}
		return requestImage{}, Code("attachment_io")
	}
	defer lock.Close()
	if cached, found := readRequestVariant(path, ref, key, target, alpha); found {
		cached.sourcePath = sourcePath
		return cached, ctx.Err()
	}
	version, err := projectRequestImage(ctx, ref, key, stored, format, target, targetBytes, alpha)
	if err != nil {
		return requestImage{}, err
	}
	if err := writeRequestVariant(ctx, path, version.data); err != nil {
		if ctx.Err() != nil {
			return requestImage{}, ctx.Err()
		}
		return requestImage{}, Code("attachment_io")
	}
	version.sourcePath = sourcePath
	return version, nil
}
