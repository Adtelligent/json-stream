package source

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
)

func Read(path string) (content []byte, name string, err error) {
	if strings.Contains(path, ",") {
		return readList(path)
	}

	info, err := os.Stat(path)
	if err != nil {
		return nil, "", err
	}
	if !info.IsDir() {
		content, err := os.ReadFile(path)
		if err != nil {
			return nil, "", err
		}
		return content, info.Name(), nil
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, "", err
	}
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !isPackageSource(entry.Name()) {
			continue
		}
		paths = append(paths, filepath.Join(path, entry.Name()))
	}
	if len(paths) == 0 {
		return nil, "", fmt.Errorf("%s: no .go files besides tests and generated output", path)
	}

	content, err = combine(paths)
	if err != nil {
		return nil, "", err
	}
	return content, info.Name(), nil
}

func isPackageSource(name string) bool {
	return strings.HasSuffix(name, ".go") &&
		!strings.HasSuffix(name, "_test.go") &&
		!strings.HasSuffix(name, ".gen.go") &&
		!strings.HasSuffix(name, ".qtpl.go")
}

func readList(paths string) ([]byte, string, error) {
	files := splitByComma(paths)
	if len(files) == 0 {
		return nil, "", os.ErrNotExist
	}

	info, err := os.Stat(files[0])
	if err != nil {
		return nil, "", err
	}

	content, err := combine(files)
	if err != nil {
		return nil, "", err
	}
	return content, info.Name(), nil
}

func combine(paths []string) ([]byte, error) {
	var (
		packageName string
		allImports  []string
		bodies      []string
	)
	importSet := make(map[string]struct{}, len(paths))
	fset := token.NewFileSet()

	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}

		file, err := parser.ParseFile(fset, path, data, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}

		if packageName == "" {
			packageName = file.Name.Name
		}

		for _, imp := range importClausesOf(file) {
			if _, exists := importSet[imp]; exists {
				continue
			}
			importSet[imp] = struct{}{}
			allImports = append(allImports, imp)
		}
		bodies = append(bodies, bodyOf(data, file))
	}

	var out strings.Builder
	out.WriteString("package " + packageName + "\n\n")
	if len(allImports) > 0 {
		out.WriteString("import (\n")
		for _, imp := range allImports {
			out.WriteString("\t" + imp + "\n")
		}
		out.WriteString(")\n")
	}
	for _, body := range bodies {
		out.WriteString(body)
	}

	return []byte(out.String()), nil
}

func importClausesOf(file *ast.File) []string {
	clauses := make([]string, 0, len(file.Imports))
	for _, spec := range file.Imports {
		if spec.Name != nil {
			clauses = append(clauses, spec.Name.Name+" "+spec.Path.Value)
			continue
		}
		clauses = append(clauses, spec.Path.Value)
	}
	return clauses
}

func bodyOf(src []byte, file *ast.File) string {
	cuts := make([]cut, 0, 1+len(file.Decls))
	cuts = append(cuts, cut{offsetIn(file, file.Package), offsetIn(file, file.Name.End())})
	for _, decl := range file.Decls {
		imports, ok := decl.(*ast.GenDecl)
		if !ok || imports.Tok != token.IMPORT {
			continue
		}
		cuts = append(cuts, cut{offsetIn(file, imports.Pos()), offsetIn(file, imports.End())})
	}

	var body strings.Builder
	body.Grow(len(src))
	kept := 0
	for _, c := range cuts {
		body.Write(src[kept:c.from])
		kept = c.to
	}
	body.Write(src[kept:])
	return body.String()
}

type cut struct{ from, to int }

func offsetIn(file *ast.File, pos token.Pos) int {
	return int(pos - file.FileStart)
}

func splitByComma(s string) []string {
	parts := strings.Split(s, ",")
	paths := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			paths = append(paths, trimmed)
		}
	}
	return paths
}
