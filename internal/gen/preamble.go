package gen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

const importPlaceholder = "{imports}"

type goImport struct {
	qualifier string
	clause    string
}

type namedPackages map[string]struct{}

func (n namedPackages) has(qualifier string) bool {
	_, ok := n[qualifier]
	return ok
}

func importClause(groups [][]goImport, uses func(qualifier string) bool) string {
	blocks := make([]string, 0, len(groups))
	for _, candidates := range groups {
		lines := make([]string, 0, len(candidates))
		for _, candidate := range candidates {
			if uses(candidate.qualifier) {
				lines = append(lines, candidate.clause)
			}
		}
		if len(lines) > 0 {
			blocks = append(blocks, strings.Join(lines, "\n"))
		}
	}
	return strings.Join(blocks, "\n\n")
}

type preamble struct {
	named    namedPackages
	closesAt int
}

func writeImports(file []byte, groups ...[]goImport) (string, error) {
	read, err := readPreamble(file)
	if err != nil {
		return "", err
	}
	clause := importClause(groups, read.named.has)

	var out strings.Builder
	out.Grow(len(file) + len(clause) + 1)
	out.Write(file[:read.closesAt])
	out.WriteString(clause)
	out.WriteByte('\n')
	out.Write(file[read.closesAt:])
	return out.String(), nil
}

func readPreamble(file []byte) (preamble, error) {
	fset := token.NewFileSet()
	parsed, err := parser.ParseFile(fset, "generated.go", file, parser.SkipObjectResolution)
	if err != nil {
		return preamble{}, fmt.Errorf("cant read which packages the generated file names: %w", err)
	}

	closesAt := -1
	for _, decl := range parsed.Decls {
		block, ok := decl.(*ast.GenDecl)
		if !ok || block.Tok != token.IMPORT || !block.Rparen.IsValid() {
			continue
		}
		closesAt = fset.Position(block.Rparen).Offset
		break
	}
	if closesAt < 0 {
		return preamble{}, fmt.Errorf("cant read which packages the generated file names: it carries no import block to fill")
	}

	named := make(namedPackages)
	ast.Inspect(parsed, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok {
			named[id.Name] = struct{}{}
		}
		return true
	})
	return preamble{named: named, closesAt: closesAt}, nil
}
