// Package vips binds the fixed libvips build shared with the DSH image encoder.
package vips

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"unsafe"
)

var (
	ErrUnavailable = errors.New("matching libvips not available")
	errRender      = errors.New("libvips image operation failed")
	loadOnce       = sync.OnceValue(loadLibrary)
)

// GValue consists of a GType followed by its two data words on the supported
// 64-bit architectures. Property setters avoid C variadic calls.
type value struct {
	typeID uintptr
	data   [2]uintptr
}

type library struct {
	version                                    func(int32) int32
	init                                       func(string) int32
	cacheLimit                                 func(int32)
	clearError                                 func()
	newOperation                               func(string) uintptr
	build                                      func(*uintptr) int32
	unref, unrefOutputs, unrefArea             func(uintptr)
	copyBlob                                   func(unsafe.Pointer, uintptr) uintptr
	getBlob                                    func(uintptr, *uintptr) unsafe.Pointer
	copyMemory                                 func(uintptr) uintptr
	width, height, format, hasAlpha            func(uintptr) int32
	interpretation                             func(uintptr) int32
	metadataType                               func(uintptr, string) uintptr
	initValue                                  func(*value, uintptr) *value
	unsetValue                                 func(*value)
	setProperty, getProperty                   func(uintptr, string, *value)
	typeFromName                               func(string) uintptr
	setInt, setBool, setEnum                   func(*value, int32)
	setFlags                                   func(*value, uint32)
	setDouble                                  func(*value, float64)
	setString                                  func(*value, string)
	setObject, setBox                          func(*value, uintptr)
	dupObject, getBox                          func(*value) uintptr
	imageType, blobType, accessType            func() uintptr
	interpretationType, formatType, kernelType func() uintptr
	keepType, subsampleType, failOnType        func() uintptr
	intentType                                 func() uintptr
}

func candidates() []string {
	bin, err := os.Executable()
	if err != nil {
		return nil
	}
	dir := filepath.Dir(bin)
	if resolved, err := filepath.EvalSymlinks(bin); err == nil {
		dir = filepath.Dir(resolved)
	}
	arch := map[string]string{"amd64": "x64", "arm64": "arm64"}[runtime.GOARCH]
	if arch == "" {
		return nil
	}
	var name string
	var packages []string
	switch runtime.GOOS {
	case "darwin":
		name = "libvips-cpp.8.18.7.dylib"
		packages = []string{"sharp-libvips-darwin-" + arch}
	case "linux":
		name = "libvips-cpp.so.8.18.7"
		packages = []string{"sharp-libvips-linux-" + arch, "sharp-libvips-linuxmusl-" + arch}
	case "windows":
		name = "libvips-42.dll"
		packages = []string{"sharp-win32-" + arch}
	default:
		return nil
	}
	paths := []string{filepath.Join(dir, name)}
	for _, root := range []string{dir, filepath.Dir(dir)} {
		for _, pkg := range packages {
			paths = append(paths, filepath.Join(root, "node_modules", "@img", pkg, "lib", name))
		}
	}
	return paths
}

func loadLibrary() *library {
	for _, path := range candidates() {
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
			continue
		}
		native, err := openLibrary(path)
		if err != nil {
			continue
		}
		lib := &library{}
		if lib.bind(native) == nil && lib.version(0) == 8 && lib.version(1) == 18 && lib.version(2) == 7 &&
			lib.init("dsh-go") == 0 {
			// Sequential decoders must not leak into future requests through
			// the global operation cache. DSH's on-disk cache remains active.
			lib.cacheLimit(0)
			return lib
		}
		native.close()
	}
	return nil
}

func (lib *library) bind(native libraryHandle) error {
	for _, symbol := range []struct {
		name string
		dest any
	}{
		{"vips_version", &lib.version}, {"vips_init", &lib.init}, {"vips_cache_set_max", &lib.cacheLimit},
		{"vips_error_clear", &lib.clearError}, {"vips_operation_new", &lib.newOperation},
		{"vips_cache_operation_buildp", &lib.build}, {"vips_object_unref_outputs", &lib.unrefOutputs},
		{"g_object_unref", &lib.unref}, {"vips_area_unref", &lib.unrefArea},
		{"vips_blob_copy", &lib.copyBlob}, {"vips_blob_get", &lib.getBlob}, {"vips_image_copy_memory", &lib.copyMemory},
		{"vips_image_get_width", &lib.width}, {"vips_image_get_height", &lib.height},
		{"vips_image_get_format", &lib.format}, {"vips_image_hasalpha", &lib.hasAlpha},
		{"vips_image_get_interpretation", &lib.interpretation}, {"vips_image_get_typeof", &lib.metadataType},
		{"g_value_init", &lib.initValue}, {"g_value_unset", &lib.unsetValue},
		{"g_object_set_property", &lib.setProperty}, {"g_object_get_property", &lib.getProperty},
		{"g_type_from_name", &lib.typeFromName}, {"g_value_set_int", &lib.setInt},
		{"g_value_set_boolean", &lib.setBool}, {"g_value_set_enum", &lib.setEnum},
		{"g_value_set_flags", &lib.setFlags}, {"g_value_set_double", &lib.setDouble}, {"g_value_set_string", &lib.setString},
		{"g_value_set_object", &lib.setObject}, {"g_value_dup_object", &lib.dupObject},
		{"g_value_set_boxed", &lib.setBox}, {"g_value_get_boxed", &lib.getBox},
		{"vips_image_get_type", &lib.imageType}, {"vips_blob_get_type", &lib.blobType},
		{"vips_access_get_type", &lib.accessType}, {"vips_interpretation_get_type", &lib.interpretationType},
		{"vips_band_format_get_type", &lib.formatType}, {"vips_kernel_get_type", &lib.kernelType},
		{"vips_foreign_keep_get_type", &lib.keepType}, {"vips_foreign_subsample_get_type", &lib.subsampleType},
		{"vips_fail_on_get_type", &lib.failOnType}, {"vips_intent_get_type", &lib.intentType},
	} {
		if err := native.bind(symbol.name, symbol.dest); err != nil {
			return err
		}
	}
	return nil
}
