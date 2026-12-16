package source_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Adtelligent/json-stream/internal/source"
)

const holderAfterGarbageComment = `/*
package foo is the old name.
*/

package realpkg

type Holder struct {
	Id string
}
`

const holderAfterQuietComment = `/*
package foo
*/

package realpkg

type Holder struct {
	Id string
}
`

const holderWithoutComment = `package realpkg

type Holder struct {
	Id string
}
`

const secondHolder = `package realpkg

type Other struct {
	Name string
}
`

func TestPackageNameComesFromTheClauseNotACommentInMultifileModes(t *testing.T) {
	sources := []struct {
		name   string
		source string
	}{
		{"block comment whose package line does not parse as a clause", holderAfterGarbageComment},
		{"block comment whose package line parses as a clause", holderAfterQuietComment},
		{"no comment before the clause", holderWithoutComment},
	}

	for _, src := range sources {
		t.Run(src.name, func(t *testing.T) {
			t.Run("directory mode", func(t *testing.T) {
				dir := t.TempDir()
				writeSource(t, filepath.Join(dir, "holder.go"), src.source)

				content, _, err := source.Read(dir)
				if err != nil {
					t.Fatalf("source.Read: %v", err)
				}
				if got := packageClauseOf(t, content); got != "realpkg" {
					t.Errorf("combined package clause = %q, want %q", got, "realpkg")
				}
			})

			t.Run("comma separated list mode", func(t *testing.T) {
				dir := t.TempDir()
				first := filepath.Join(dir, "holder.go")
				second := filepath.Join(dir, "other.go")
				writeSource(t, first, src.source)
				writeSource(t, second, secondHolder)

				content, _, err := source.Read(first + "," + second)
				if err != nil {
					t.Fatalf("source.Read: %v", err)
				}
				if got := packageClauseOf(t, content); got != "realpkg" {
					t.Errorf("combined package clause = %q, want %q", got, "realpkg")
				}
			})
		})
	}
}

const holderWithPackageLineInALiteral = "package realpkg\n\n" +
	"const Doc = `hello\npackage x`\n\n" +
	"type Holder struct {\n\tId string `json:\"id\"`\n}\n"

const otherWithImportLineInAComment = `package realpkg

/*
import (
	"os"
)
*/

type Other struct {
	Name string
}
`

func TestCombinedSourceKeepsLinesInsideLiteralsAndComments(t *testing.T) {
	sources := []struct {
		name     string
		source   string
		wantType string
		wantKept string
	}{
		{
			name:     "package line inside a raw string literal",
			source:   holderWithPackageLineInALiteral,
			wantType: "Holder",
			wantKept: "`hello\npackage x`",
		},
		{
			name:     "import clause inside a block comment",
			source:   otherWithImportLineInAComment,
			wantType: "Other",
			wantKept: "/*\nimport (\n\t\"os\"\n)\n*/",
		},
	}

	for _, src := range sources {
		t.Run(src.name, func(t *testing.T) {
			forEachMultifileMode(t, src.source, func(t *testing.T, content []byte) {
				file := parseCombined(t, content)
				if !strings.Contains(string(content), src.wantKept) {
					t.Errorf("combined source lost %q\ncombined source:\n%s", src.wantKept, content)
				}
				if !slices.Contains(declaredTypes(file), src.wantType) {
					t.Errorf("combined source declares no type %s\ncombined source:\n%s", src.wantType, content)
				}
			})
		})
	}
}

const holderWithRealImports = `package realpkg

import (
	"os"
	sp "strings"
)

/*
import (
	"net/http"
)
*/

type Holder struct {
	Id string
}

var _ = os.Stdout
var _ = sp.Contains
`

const otherWithADuplicateImport = `package realpkg

import "os"

type Other struct {
	Name string
}

var _ = os.Stderr
`

func TestCombinedSourceTakesImportsFromTheAST(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "holder.go")
	second := filepath.Join(dir, "other.go")
	writeSource(t, first, holderWithRealImports)
	writeSource(t, second, otherWithADuplicateImport)

	content, _, err := source.Read(first + "," + second)
	if err != nil {
		t.Fatalf("source.Read: %v", err)
	}
	parseCombined(t, content)

	got := importBlockOf(t, content)
	want := []string{"\t\"os\"", "\tsp \"strings\""}
	if len(got) != len(want) {
		t.Fatalf("combined import clause = %q, want %q", got, want)
	}
	for i, clause := range want {
		if got[i] != clause {
			t.Errorf("combined import %d = %q, want %q", i, got[i], clause)
		}
	}
}

func forEachMultifileMode(t *testing.T, src string, check func(*testing.T, []byte)) {
	t.Helper()

	t.Run("directory mode", func(t *testing.T) {
		dir := t.TempDir()
		writeSource(t, filepath.Join(dir, "holder.go"), src)

		content, _, err := source.Read(dir)
		if err != nil {
			t.Fatalf("source.Read: %v", err)
		}
		check(t, content)
	})

	t.Run("comma separated list mode", func(t *testing.T) {
		dir := t.TempDir()
		first := filepath.Join(dir, "holder.go")
		second := filepath.Join(dir, "other.go")
		writeSource(t, first, src)
		writeSource(t, second, secondHolder)

		content, _, err := source.Read(first + "," + second)
		if err != nil {
			t.Fatalf("source.Read: %v", err)
		}
		check(t, content)
	})
}

func parseCombined(t *testing.T, src []byte) *ast.File {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "combined.go", src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("combined source does not parse: %v\ncombined source:\n%s", err, src)
	}
	return file
}

func importBlockOf(t *testing.T, src []byte) []string {
	t.Helper()
	const openClause = "import (\n"
	const closeClause = "\n)\n"

	text := string(src)
	start := strings.Index(text, openClause)
	if start == -1 {
		return nil
	}
	rest := text[start+len(openClause):]
	end := strings.Index(rest, closeClause)
	if end == -1 {
		t.Fatalf("combined import clause is never closed\n%s", src)
	}
	return strings.Split(rest[:end], "\n")
}

func writeSource(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func packageClauseOf(t *testing.T, src []byte) string {
	t.Helper()
	return parseCombined(t, src).Name.Name
}

func TestUnparsableSourceNamesTheFile(t *testing.T) {
	dir := t.TempDir()
	broken := filepath.Join(dir, "broken.go")
	writeSource(t, broken, "type Holder struct {\n\tId string\n}\n")

	_, _, err := source.Read(dir)
	if err == nil {
		t.Fatal("source.Read succeeded on a source without a package clause")
	}
	if !strings.Contains(err.Error(), broken) {
		t.Errorf("error %q does not name the file that failed to parse (%s)", err, broken)
	}
}

const packageSource = `package realpkg

type Holder struct {
	Id string
}
`

func TestDirectoryIsOnePackageWithoutPreviousOutputTestsOrSubdirectories(t *testing.T) {
	dir := t.TempDir()
	writeSource(t, filepath.Join(dir, "x.pb.go"), packageSource)

	firstRun, _, err := source.Read(dir)
	if err != nil {
		t.Fatalf("source.Read on a clean directory: %v", err)
	}

	writeSource(t, filepath.Join(dir, "x.gen.go"), "package realpkg\n\ntype FieldsLimiter struct{}\n")
	writeSource(t, filepath.Join(dir, "unmarshalling.gen.go"), "package realpkg\n\ntype NoOpFieldRedefiner struct{}\n")
	writeSource(t, filepath.Join(dir, "x.gen.qtpl.go"), "package realpkg\n\ntype QtplOutput struct{}\n")
	writeSource(t, filepath.Join(dir, "foo_test.go"), "package realpkg\n\ntype TestOnly struct{}\n")
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatalf("mkdir sub: %v", err)
	}
	writeSource(t, filepath.Join(dir, "sub", "other.go"), "package sub\n\ntype Nested struct{}\n")

	rerun, _, err := source.Read(dir)
	if err != nil {
		t.Fatalf("source.Read on a directory with previous output: %v", err)
	}

	if got := declaredTypes(parseCombined(t, rerun)); !slices.Equal(got, []string{"Holder"}) {
		t.Errorf("input declares %q, want only the types of x.pb.go [Holder]\ncombined source:\n%s", got, rerun)
	}
	if string(rerun) != string(firstRun) {
		t.Errorf("rerun input differs from the first run\nfirst run:\n%s\nrerun:\n%s", firstRun, rerun)
	}
}

func declaredTypes(file *ast.File) []string {
	var names []string
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.TYPE {
			continue
		}
		for _, spec := range gen.Specs {
			if typeSpec, ok := spec.(*ast.TypeSpec); ok {
				names = append(names, typeSpec.Name.Name)
			}
		}
	}
	return names
}

func TestSingleFileAndCommaListAreTakenAsGiven(t *testing.T) {
	dir := t.TempDir()
	generated := filepath.Join(dir, "x.gen.go")
	testFile := filepath.Join(dir, "foo_test.go")
	qtplFile := filepath.Join(dir, "x.gen.qtpl.go")
	const generatedSource = "package realpkg\n\ntype FieldsLimiter struct{}\n"
	writeSource(t, generated, generatedSource)
	writeSource(t, testFile, "package realpkg\n\ntype TestOnly struct{}\n")
	writeSource(t, qtplFile, "package realpkg\n\ntype QtplOutput struct{}\n")

	t.Run("single file", func(t *testing.T) {
		content, name, err := source.Read(generated)
		if err != nil {
			t.Fatalf("source.Read: %v", err)
		}
		if string(content) != generatedSource {
			t.Errorf("content = %q, want the file as is %q", content, generatedSource)
		}
		if name != "x.gen.go" {
			t.Errorf("name = %q, want %q", name, "x.gen.go")
		}
	})

	t.Run("comma separated list", func(t *testing.T) {
		content, name, err := source.Read(generated + "," + testFile + "," + qtplFile)
		if err != nil {
			t.Fatalf("source.Read: %v", err)
		}
		want := []string{"FieldsLimiter", "TestOnly", "QtplOutput"}
		if got := declaredTypes(parseCombined(t, content)); !slices.Equal(got, want) {
			t.Errorf("input declares %q, want every listed file %q", got, want)
		}
		if name != "x.gen.go" {
			t.Errorf("name = %q, want %q", name, "x.gen.go")
		}
	})
}

func TestDirectoryWithoutPackageSourceNamesTheDirectory(t *testing.T) {
	dir := t.TempDir()
	writeSource(t, filepath.Join(dir, "x.gen.go"), "package realpkg\n\ntype FieldsLimiter struct{}\n")
	writeSource(t, filepath.Join(dir, "foo_test.go"), "package realpkg\n\ntype TestOnly struct{}\n")

	content, _, err := source.Read(dir)
	if err == nil {
		t.Fatalf("source.Read succeeded on a directory without package source, returned:\n%s", content)
	}
	if !strings.Contains(err.Error(), dir) {
		t.Errorf("error %q does not name the directory %s", err, dir)
	}
}
