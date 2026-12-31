// Package exercise creates the same runnable starters for the CLI and web reader.
package exercise

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const shopChapter = 5

// StartDemo materializes the complete example outside the learner's chapter
// directory. Using learn directly pulls in every later file in that package.
func StartDemo(src, dst string) error {
	return generate(src, dst, shopChapter, false)
}

// On a jump to a later chapter we seed missing prerequisites from the
// reference. Only the requested chapter gets a deliberately incomplete body.
func Start(src, dst string, index int) error {
	return generate(src, dst, index, true)
}

func generate(src, dst string, index int, withStarter bool) error {
	if _, err := os.Stat(src); err != nil {
		return fmt.Errorf("请先进入仓库的 go 目录：%w", err)
	}
	if err := ensureDir(dst); err != nil {
		return err
	}
	for i, ex := range Chapters[:index] {
		for _, suffix := range []string{".go", "_test.go"} {
			file := fmt.Sprintf("%02d_%s%s", i+1, ex.Name, suffix)
			data, err := os.ReadFile(filepath.Join(src, file))
			if err != nil {
				return err
			}
			if withStarter && i+1 == index && suffix == ".go" {
				data, err = ex.Starter(data)
				if err != nil {
					return err
				}
			}
			if err = writeOnce(filepath.Join(dst, file), data); err != nil {
				return err
			}
		}
	}
	// Keep examples runnable against the learner's code, including earlier
	// chapters. A later start must not replace a customized main.go.
	for _, demo := range []struct {
		chapter    int
		name, root string
	}{
		{shopChapter, "shop", src}, {7, "quote", src}, {17, "repair", filepath.Dir(src)}, {20, "team", src},
	} {
		if index < demo.chapter {
			continue
		}
		dir := filepath.Join(dst, "cmd")
		if err := ensureDir(dir); err != nil {
			return err
		}
		dir = filepath.Join(dir, demo.name)
		if err := ensureDir(dir); err != nil {
			return err
		}
		code, err := os.ReadFile(filepath.Join(demo.root, "cmd", demo.name, "main.go"))
		if err != nil {
			return err
		}
		code = bytes.Replace(code, []byte(`"dsh-lesson/learn"`), []byte(strconv.Quote("dsh-lesson/"+filepath.Base(dst))), 1)
		if err = writeOnce(filepath.Join(dir, "main.go"), code); err != nil {
			return err
		}
	}
	return nil
}

func ensureDir(dir string) error {
	if err := os.Mkdir(dir, 0755); err != nil && !os.IsExist(err) {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() {
		return fmt.Errorf("%s 必须是普通目录", dir)
	}
	return nil
}

func writeOnce(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if os.IsExist(err) {
		if info, statErr := os.Lstat(path); statErr == nil && info.Mode().IsRegular() {
			return nil
		}
		return fmt.Errorf("练习路径已被占用：%s", path)
	}
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

func (ex Chapter) Starter(data []byte) ([]byte, error) {
	files := token.NewFileSet()
	f, err := parser.ParseFile(files, ex.Name, data, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != ex.Function {
			continue
		}
		from, to := files.Position(fn.Body.Lbrace).Offset, files.Position(fn.Body.Rbrace).Offset
		s := string(data[:from+1]) + "\n// TODO " + ex.Goal + "\n" + ex.initial + "\n" + string(data[to:])
		return trimImports(s)
	}
	return nil, fmt.Errorf("找不到练习函数 %s", ex.Function)
}

// The reference may import packages not used by the starter (e.g. slices).
// A versioned path may need an explicit local name, e.g. yaml/v3.
func trimImports(source string) ([]byte, error) {
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "exercise.go", source, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if expr, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := expr.X.(*ast.Ident); ok {
				used[id.Name] = true
			}
		}
		return true
	})
	for _, decl := range f.Decls {
		if group, ok := decl.(*ast.GenDecl); ok && group.Tok == token.IMPORT {
			kept := group.Specs[:0]
			for _, s := range group.Specs {
				spec := s.(*ast.ImportSpec)
				path := strings.Trim(spec.Path.Value, "\"")
				name := filepath.Base(path)
				if spec.Name != nil {
					name = spec.Name.Name
				} else if !used[name] && strings.HasPrefix(name, "v") {
					// A major version suffix is part of a module path. The
					// selector in this file often uses the preceding name.
					if major, err := strconv.Atoi(name[1:]); err == nil && major >= 2 {
						name = filepath.Base(filepath.Dir(path))
					}
				}
				if used[name] || name == "_" || name == "." {
					kept = append(kept, s)
				}
			}
			group.Specs = kept
		}
	}
	var out bytes.Buffer
	if err := format.Node(&out, fs, f); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
