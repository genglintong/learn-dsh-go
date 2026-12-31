//go:build (darwin || linux) && (amd64 || arm64)

package vips

import "github.com/ebitengine/purego"

type libraryHandle uintptr

func openLibrary(path string) (libraryHandle, error) {
	handle, err := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_LOCAL)
	return libraryHandle(handle), err
}

func (handle libraryHandle) bind(name string, target any) error {
	symbol, err := purego.Dlsym(uintptr(handle), name)
	if err == nil {
		purego.RegisterFunc(target, symbol)
	}
	return err
}

func (handle libraryHandle) close() {
	_ = purego.Dlclose(uintptr(handle))
}
