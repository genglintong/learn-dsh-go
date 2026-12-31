package vips

import (
	"context"
	"runtime"
	"unsafe"
)

const (
	sequentialAccess = 1
	failOnError      = 2
	lanczos3         = 5
	cmyk             = 15
	shortLab         = 21
	sRGB             = 22
	rgb16            = 25
	gray16           = 26
	perceptualIntent = 0
	jpegSubsample    = 1
)

type Options struct {
	Format                    string
	SourceWidth, SourceHeight int
	Width, Height             int
	Orientation               int
	FitInside                 bool
	TargetBytes               int64
	Qualities                 [3]int
	WebPEffort                int
}

type Image struct {
	Data          []byte
	Width, Height int
	MediaType     string
}

type property struct {
	name   string
	typeID uintptr
	assign func(*value)
}

func (lib *library) operation(name string, options []property, output string, outputType uintptr, consume func(*value)) error {
	operation := lib.newOperation(name)
	if operation == 0 {
		lib.clearError()
		return errRender
	}
	defer func() { lib.unref(operation) }()
	for _, option := range options {
		var input value
		lib.initValue(&input, option.typeID)
		option.assign(&input)
		lib.setProperty(operation, option.name, &input)
		lib.unsetValue(&input)
	}
	if lib.build(&operation) != 0 {
		lib.clearError()
		return errRender
	}
	defer lib.unrefOutputs(operation)
	var result value
	lib.initValue(&result, outputType)
	defer lib.unsetValue(&result)
	lib.getProperty(operation, output, &result)
	consume(&result)
	return nil
}

func (lib *library) image(op string, options ...property) (uintptr, error) {
	var result uintptr
	err := lib.operation(op, options, "out", lib.imageType(), func(value *value) {
		result = lib.dupObject(value)
	})
	if err == nil && result == 0 {
		err = errRender
	}
	return result, err
}

func (lib *library) input(image uintptr) property {
	return property{"in", lib.imageType(), func(v *value) { lib.setObject(v, image) }}
}

func (lib *library) enum(name string, typeID uintptr, number int32) property {
	return property{name, typeID, func(v *value) { lib.setEnum(v, number) }}
}

func (lib *library) integer(name string, number int) property {
	return property{name, lib.typeFromName("gint"), func(v *value) { lib.setInt(v, int32(number)) }}
}

func (lib *library) double(name string, number float64) property {
	return property{name, lib.typeFromName("gdouble"), func(v *value) { lib.setDouble(v, number) }}
}

func (lib *library) string(name, data string) property {
	return property{name, lib.typeFromName("gchararray"), func(v *value) { lib.setString(v, data) }}
}

func (lib *library) bool(name string, enabled bool) property {
	number := int32(0)
	if enabled {
		number = 1
	}
	return property{name, lib.typeFromName("gboolean"), func(v *value) { lib.setBool(v, number) }}
}

func (options Options) rawAxes() (int, int, int, int) {
	if options.Orientation >= 5 {
		return options.SourceHeight, options.SourceWidth, options.Height, options.Width
	}
	return options.SourceWidth, options.SourceHeight, options.Width, options.Height
}

// Match the inside/fill resize and the no-enlargement rule used by Sharp.
func shrink(width, height, targetWidth, targetHeight int, inside bool) (float64, float64) {
	x := max(1, float64(width)/float64(targetWidth))
	y := max(1, float64(height)/float64(targetHeight))
	if inside {
		x, y = max(x, y), max(x, y)
	}
	return min(x, float64(width)), min(y, float64(height))
}

func jpegShrink(factor float64) int {
	for _, candidate := range [...]int{8, 4, 2} {
		if factor >= float64(candidate) {
			if int(factor) == candidate {
				return candidate / 2
			}
			return candidate
		}
	}
	return 1
}

func (lib *library) load(data []byte, options Options, shrinkFactor float64) (uintptr, error) {
	blob := lib.copyBlob(unsafe.Pointer(unsafe.SliceData(data)), uintptr(len(data)))
	runtime.KeepAlive(data)
	if blob == 0 {
		return 0, errRender
	}
	defer lib.unrefArea(blob)
	decoder := []property{
		{"buffer", lib.blobType(), func(v *value) { lib.setBox(v, blob) }},
		lib.enum("access", lib.accessType(), sequentialAccess),
		lib.enum("fail-on", lib.failOnType(), failOnError),
	}
	switch options.Format {
	case "jpeg":
		if factor := jpegShrink(shrinkFactor); factor > 1 {
			decoder = append(decoder, lib.integer("shrink", factor))
		}
	case "webp":
		if shrinkFactor > 1 {
			decoder = append(decoder, lib.double("scale", 1/shrinkFactor))
		}
	}
	return lib.image(options.Format+"load_buffer", decoder...)
}

// libvips checks the animation container and decodes page 0 by default, the
// same page range that Sharp uses to admit and normalize an animated WebP.
func ValidateWebP(data []byte) error {
	lib := loadOnce()
	if lib == nil {
		return ErrUnavailable
	}
	raster, err := lib.load(data, Options{Format: "webp"}, 1)
	if err != nil {
		return err
	}
	defer lib.unref(raster)
	decoded := lib.copyMemory(raster)
	if decoded == 0 {
		lib.clearError()
		return errRender
	}
	lib.unref(decoded)
	return nil
}

func (lib *library) applyInputProfile(raster uintptr) (uintptr, error) {
	space := lib.interpretation(raster)
	hasProfile := lib.metadataType(raster, "icc-profile-data") != 0
	if (!hasProfile || space == shortLab || space == gray16) && space != cmyk {
		return raster, nil
	}
	profile, depth := "srgb", 8
	if space == rgb16 {
		profile, depth = "p3", 16
	}
	options := []property{lib.input(raster), lib.string("output-profile", profile),
		lib.enum("intent", lib.intentType(), perceptualIntent)}
	if hasProfile {
		converted, err := lib.image("icc_transform", append(options, lib.bool("embedded", true), lib.integer("depth", depth))...)
		if err != nil {
			// Sharp continues with the decoded raster if its embedded profile is invalid.
			return raster, nil
		}
		return converted, nil
	}
	return lib.image("icc_transform", append(options, lib.string("input-profile", "cmyk"))...)
}

func (lib *library) encode(ctx context.Context, raster uintptr, alpha bool, options Options) (Image, error) {
	operation, media := "jpegsave_buffer", "image/jpeg"
	properties := []property{
		lib.input(raster), {"keep", lib.keepType(), func(v *value) { lib.setFlags(v, 0) }},
	}
	if alpha {
		operation, media = "webpsave_buffer", "image/webp"
		properties = append(properties, lib.integer("effort", options.WebPEffort), lib.integer("alpha-q", 100))
	} else {
		properties = append(properties, lib.enum("subsample-mode", lib.subsampleType(), jpegSubsample),
			lib.bool("optimize-coding", true))
	}
	var smallest []byte
	for _, quality := range options.Qualities {
		if err := ctx.Err(); err != nil {
			return Image{}, err
		}
		var candidate []byte
		err := lib.operation(operation, append(properties, lib.integer("Q", quality)), "buffer", lib.blobType(),
			func(value *value) {
				if blob := lib.getBox(value); blob != 0 {
					var size uintptr
					if data := lib.getBlob(blob, &size); data != nil {
						candidate = append([]byte(nil), unsafe.Slice((*byte)(data), size)...)
					}
				}
			})
		if err != nil || len(candidate) == 0 {
			return Image{}, errRender
		}
		if smallest == nil || len(candidate) < len(smallest) {
			smallest = candidate
		}
		if int64(len(candidate)) <= options.TargetBytes {
			break
		}
	}
	if err := ctx.Err(); err != nil {
		return Image{}, err
	}
	return Image{Data: smallest, Width: int(lib.width(raster)), Height: int(lib.height(raster)), MediaType: media}, nil
}

func Render(ctx context.Context, data []byte, options Options) (Image, error) {
	lib := loadOnce()
	if lib == nil {
		return Image{}, ErrUnavailable
	}
	switch options.Format {
	case "png", "jpeg", "webp", "gif":
	default:
		return Image{}, errRender
	}
	if err := ctx.Err(); err != nil {
		return Image{}, err
	}
	width, height, targetWidth, targetHeight := options.rawAxes()
	x, y := shrink(width, height, targetWidth, targetHeight, options.FitInside)
	raster, err := lib.load(data, options, min(x, y))
	if err != nil {
		return Image{}, err
	}
	defer lib.unref(raster)

	alpha := lib.hasAlpha(raster) != 0
	profiled, err := lib.applyInputProfile(raster)
	if err != nil {
		return Image{}, err
	}
	if profiled != raster {
		defer lib.unref(profiled)
	}
	raster = profiled
	x, y = shrink(int(lib.width(raster)), int(lib.height(raster)), targetWidth, targetHeight, options.FitInside)
	if x != 1 || y != 1 {
		format := lib.format(raster)
		if alpha {
			blended, err := lib.image("premultiply", lib.input(raster))
			if err != nil {
				return Image{}, err
			}
			defer lib.unref(blended)
			raster, err = lib.image("cast", lib.input(blended), lib.enum("format", lib.formatType(), format))
			if err != nil {
				return Image{}, err
			}
			defer lib.unref(raster)
		}
		raster, err = lib.image("resize", lib.input(raster), lib.double("scale", 1/x), lib.double("vscale", 1/y),
			lib.enum("kernel", lib.kernelType(), lanczos3))
		if err != nil {
			return Image{}, err
		}
		defer lib.unref(raster)
		if alpha {
			unblended, err := lib.image("unpremultiply", lib.input(raster))
			if err != nil {
				return Image{}, err
			}
			defer lib.unref(unblended)
			raster, err = lib.image("cast", lib.input(unblended), lib.enum("format", lib.formatType(), format))
			if err != nil {
				return Image{}, err
			}
			defer lib.unref(raster)
		}
	}
	if options.Orientation > 1 {
		raster, err = lib.image("autorot", lib.input(raster))
		if err != nil {
			return Image{}, err
		}
		defer lib.unref(raster)
	}
	raster, err = lib.image("colourspace", lib.input(raster), lib.enum("space", lib.interpretationType(), sRGB))
	if err != nil {
		return Image{}, err
	}
	defer lib.unref(raster)
	// The quality ladder can evaluate the raster repeatedly. Materialize at
	// the output size so the sequential decoder is consumed only once.
	raster = lib.copyMemory(raster)
	if raster == 0 {
		lib.clearError()
		return Image{}, errRender
	}
	defer lib.unref(raster)
	return lib.encode(ctx, raster, alpha, options)
}
