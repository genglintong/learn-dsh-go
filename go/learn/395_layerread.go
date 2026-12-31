package learn

import (
	"errors"
	"io/fs"
	"unicode/utf8"
)

// ReadLayerFile 使用 fs.FS 让测试可以传入内存文件系统。present 只描述
// 已成功读取的文件，空文件也要交给下一步的语法检查。
func ReadLayerFile(source fs.FS, name string, optional bool) (data []byte, present bool, err error) {
	b, e := fs.ReadFile(source, name)
	if optional && errors.Is(e, fs.ErrNotExist) {
		return nil, false, nil
	}
	if e != nil {
		return nil, false, e
	}
	if !utf8.Valid(b) {
		return nil, false, fs.ErrInvalid
	}
	return b, true, nil
}
