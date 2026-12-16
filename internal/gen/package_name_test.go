package gen

import (
	"go/parser"
	"go/token"
	"testing"
)

func TestPackageNameComesFromTheDeclarationNotAComment(t *testing.T) {
	out, err := Generate(loadFixture(t, "package_in_comment.src.go"), Options{HasCopyFunctions: true})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	for _, file := range []struct {
		name    string
		content []byte
	}{
		{"structure", out.Structure},
		{"unmarshal", out.Unmarshal},
	} {
		parsed, err := parser.ParseFile(token.NewFileSet(), "", file.content, parser.PackageClauseOnly)
		if err != nil {
			t.Fatalf("parse generated %s file: %v", file.name, err)
		}
		if parsed.Name.Name != "realpkg" {
			t.Errorf("generated %s file declares package %q; want %q taken from the source declaration, not from a comment",
				file.name, parsed.Name.Name, "realpkg")
		}
	}
}
