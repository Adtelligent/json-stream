package gen

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"strings"
	"testing"
)

type preambleCase struct {
	name    string
	fixture string
	opts    Options
}

var preambleCases = []preambleCase{
	{"plain struct", "plain.src.go", Options{HasCopyFunctions: true}},
	{"plain struct without copy functions", "plain.src.go", Options{}},
	{"plain struct with bool as int", "plain.src.go", Options{HasCopyFunctions: true, IsBoolAsInt: true}},
	{"pointer to bytes", "bytes_string_ptr.src.go", Options{HasCopyFunctions: true}},
	{"pointer to bytes as a string", "bytes_string_ptr.src.go", bytesAsStringsOptions()},
	{"bytes the emitter writes nothing for", "bytes_string_untagged.src.go", bytesAsStringsOptions()},
	{"bytes as a string under a camel case json name", "bytes_string_camel.src.go", bytesAsStringsOptions()},
	{"json name that spells out a package", "json_name_names_unsafe.src.go", Options{HasCopyFunctions: true}},
	{"oneof variants", "oneof_variants.src.go", Options{HasCopyFunctions: true}},
	{"oneof variants with a required value", "oneof_variants.src.go", Options{HasCopyFunctions: true, Policy: NewFieldPolicy(FieldSettings{Required: map[string][]string{"Holder_Ref": {"Ref"}}})}},
	{"every field shape", goldenFixture, Options{HasCopyFunctions: true}},
	{"every field shape without copy functions", goldenFixture, Options{}},
	{"every field shape with bool as int", goldenFixture, Options{HasCopyFunctions: true, IsBoolAsInt: true}},
	{"every field shape with bytes as strings", goldenFixture, bytesAsStringsOptions()},
	{"every kind", "every_kind.src.go", Options{HasCopyFunctions: true}},
	{"tree", "tree.src.go", Options{HasCopyFunctions: true}},
	{"collections", "collections.src.go", Options{HasCopyFunctions: true}},
}

func bytesAsStringsOptions() Options {
	return Options{HasCopyFunctions: true, Policy: NewFieldPolicy(FieldSettings{IsAllBytesAsStrings: true})}
}

func (c preambleCase) generate(t *testing.T) Output {
	t.Helper()
	out, err := Generate(loadFixture(t, c.fixture), c.opts)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return out
}

func goFilesOf(out Output) []goldenFile {
	return []goldenFile{
		{"structure.gen.go", out.Structure},
		{"unmarshalling.gen.go", out.Unmarshal},
	}
}

func TestWriteImportsReportsAFileItCannotRead(t *testing.T) {
	_, err := writeImports([]byte("package broken\n\nimport (\n)\n\nfunc (\n"), structureImports...)
	if err == nil {
		t.Fatal("writeImports accepted a body that does not parse; want an error")
	}
	if !strings.Contains(err.Error(), "cant read which packages") {
		t.Errorf("error does not say what could not be read: %v", err)
	}
}

func TestWriteImportsReportsATemplateWithNoImportBlock(t *testing.T) {
	_, err := writeImports([]byte("package bare\n\nvar x = fmt.Sprint(1)\n"), structureImports...)
	if err == nil {
		t.Fatal("writeImports accepted a file with no import block; want an error")
	}
	if !strings.Contains(err.Error(), "no import block") {
		t.Errorf("error does not say the block is missing: %v", err)
	}
}

func TestStructureImportsAreGroupedLikeGoimports(t *testing.T) {
	for _, c := range preambleCases {
		t.Run(c.name, func(t *testing.T) {
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "structure.gen.go", c.generate(t).Structure, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("structure.gen.go does not parse: %v", err)
			}
			for i := 1; i < len(file.Imports); i++ {
				prev, next := file.Imports[i-1], file.Imports[i]
				if isStandardImport(next) && !isStandardImport(prev) {
					t.Errorf("standard library import %s follows third-party import %s", next.Path.Value, prev.Path.Value)
				}
				wantGap := 1
				if isStandardImport(prev) != isStandardImport(next) {
					wantGap = 2
				}
				if gap := fset.Position(next.Pos()).Line - fset.Position(prev.Pos()).Line; gap != wantGap {
					t.Errorf("%s and %s are %d lines apart; want %d", prev.Path.Value, next.Path.Value, gap, wantGap)
				}
			}
		})
	}
}

func isStandardImport(spec *ast.ImportSpec) bool {
	first, _, _ := strings.Cut(strings.Trim(spec.Path.Value, `"`), "/")
	return !strings.Contains(first, ".")
}

func TestImportClauseLeavesNoBlankLineForAnUnusedGroup(t *testing.T) {
	cases := []struct {
		name string
		body string
		want string
	}{
		{"standard library only", "var x = fmt.Sprint(1)", "import (\n\t\"fmt\"\n)"},
		{"third party only", "var x = proto.Clone", "import (\n\t\"github.com/golang/protobuf/proto\"\n)"},
		{"both", "var x, y = fmt.Sprint(1), proto.Clone", "import (\n\t\"fmt\"\n\n\t\"github.com/golang/protobuf/proto\"\n)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := writeImports([]byte("package p\n\nimport (\n)\n\n"+c.body+"\n"), structureImports...)
			if err != nil {
				t.Fatalf("writeImports: %v", err)
			}
			if !strings.Contains(got, c.want) {
				t.Errorf("import block is not %q:\n%s", c.want, got)
			}
		})
	}
}

func TestGeneratedFilesSilenceNoImport(t *testing.T) {
	for _, c := range preambleCases {
		t.Run(c.name, func(t *testing.T) {
			out := c.generate(t)

			for _, file := range goFilesOf(out) {
				for _, silenced := range blankDeclarations(t, file.name, file.content) {
					t.Errorf("%s silences an import with a blank declaration of %s; write the import only where the body names it", file.name, silenced)
				}
			}

			if strings.Contains(string(out.QTPL), "var _") {
				t.Errorf("qtpl silences an import with a blank declaration; write the import only where the body names it")
			}
		})
	}
}

func blankDeclarations(t *testing.T, name string, content []byte) []string {
	t.Helper()

	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, content, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("%s does not parse: %v", name, err)
	}

	var blanks []string
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok || len(value.Names) != 1 || value.Names[0].Name != "_" {
				continue
			}
			blanks = append(blanks, blankSubject(value))
		}
	}
	return blanks
}

func blankSubject(value *ast.ValueSpec) string {
	if value.Type != nil {
		return types.ExprString(value.Type)
	}
	if len(value.Values) == 1 {
		return types.ExprString(value.Values[0])
	}
	return "_"
}
