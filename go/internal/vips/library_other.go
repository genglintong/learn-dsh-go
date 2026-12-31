//go:build !((darwin || linux || windows) && (amd64 || arm64))

package vips

type libraryHandle struct{}

func openLibrary(string) (libraryHandle, error) { return libraryHandle{}, ErrUnavailable }
func (libraryHandle) bind(string, any) error    { return ErrUnavailable }
func (libraryHandle) close()                    {}
