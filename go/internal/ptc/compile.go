package ptc

import (
	"errors"
	"slices"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
	"github.com/tdewolff/parse/v2"
	"github.com/tdewolff/parse/v2/js"
)

type program struct {
	source           string
	inherited, names []string
}
type syntax struct{ imports bool }

func (s *syntax) Enter(n js.INode) js.IVisitor {
	switch t := n.(type) {
	case *js.ImportStmt, *js.ExportStmt, *js.ImportMetaExpr:
		s.imports = true
	case *js.LiteralExpr:
		if t.TokenType == js.ImportToken {
			s.imports = true
		}
	}
	return s
}
func (*syntax) Exit(js.INode) {}

// Each input gets a new lexical scope. The closure registered before the first
// statement runs reads its binding only after completion (including a throw).
// Until initialization that read throws, leaving the old binding untouched.
func compile(src string, c Config, prior []string) (program, error) {
	if len(src) > min(c.MaxMessageBytes, 1<<20) {
		return program{}, errors.New("program exceeds input limit")
	}
	build := api.Transform(src, api.TransformOptions{
		Loader: api.LoaderTS, Target: api.ESNext, TreeShaking: api.TreeShakingFalse, Charset: api.CharsetUTF8,
		Sourcefile: "program.ts", LegalComments: api.LegalCommentsNone,
	})
	if len(build.Errors) != 0 {
		return program{}, errors.New("SyntaxError: " + build.Errors[0].Text)
	}
	// Enums and namespaces emit executable IIFEs instead of being erased.
	for _, line := range strings.Split(string(build.Code), "\n") {
		if strings.Contains(line, "/* @__PURE__ */ ((") && strings.Contains(line, "=> {") {
			return program{}, errors.New("TypeScript enum or namespace is not supported in strip-only mode")
		}
	}
	ast, err := js.Parse(parse.NewInputBytes(build.Code), js.Options{Inline: c.Mode == "per-call"})
	if err != nil {
		return program{}, errors.New("SyntaxError: invalid program or top-level return")
	}
	scan := new(syntax)
	js.Walk(scan, ast)
	if scan.imports {
		return program{}, errors.New("Modules are unavailable in the course runtime")
	}
	code := string(build.Code)
	save := "__remember"
	for strings.Contains(code, save) || slices.Contains(prior, save) {
		save += "_"
	}
	seen := map[string]bool{}
	var names, inherited []string
	if c.Retains() {
		for _, decl := range ast.Scope.Declared {
			name := string(decl.Data)
			if c.Mode == "vm-script" && slices.Contains(prior, name) {
				return program{}, errors.New("SyntaxError: Identifier " + literal(name) + " has already been declared")
			}
			names = append(names, name)
			seen[name] = true
		}
		for _, name := range prior {
			if !seen[name] {
				inherited = append(inherited, name)
				names = append(names, name)
			}
		}
	}
	var wrapper strings.Builder
	wrapper.WriteString("(async function(" + save)
	for _, name := range inherited {
		wrapper.WriteString("," + name)
	}
	wrapper.WriteString("){\n\"use strict\";\n")
	for _, name := range names {
		wrapper.WriteString(save + "(" + literal(name) + ",()=>" + name + ");\n")
	}
	wrapper.WriteString(code)
	wrapper.WriteString("\n})")
	return program{wrapper.String(), inherited, names}, nil
}
