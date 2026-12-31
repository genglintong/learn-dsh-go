//go:build windows && (amd64 || arm64)

package vips

import (
	"github.com/ebitengine/purego"
	"golang.org/x/sys/windows"
)

type libraryHandle windows.Handle

func openLibrary(path string) (libraryHandle, error) {
	handle, err := windows.LoadLibraryEx(path, 0, windows.LOAD_LIBRARY_SEARCH_DLL_LOAD_DIR|windows.LOAD_LIBRARY_SEARCH_DEFAULT_DIRS)
	return libraryHandle(handle), err
}

func (handle libraryHandle) bind(name string, target any) error {
	symbol, err := windows.GetProcAddress(windows.Handle(handle), name)
	if err == nil {
		purego.RegisterFunc(target, symbol)
	}
	return err
}

func (handle libraryHandle) close() {
	_ = windows.FreeLibrary(windows.Handle(handle))
}
