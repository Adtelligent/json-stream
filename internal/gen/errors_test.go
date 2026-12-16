package gen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestGenerateReturnsErrorForSourceWithoutPackageDeclaration(t *testing.T) {
	_, err := Generate([]byte("type Broken struct{}\n"), Options{})
	if err == nil {
		t.Fatal("Generate accepted a source without a package declaration; want an error")
	}
	if !strings.Contains(err.Error(), "expected 'package'") {
		t.Errorf("error does not name the missing package clause: %v", err)
	}
}

func TestGenerateReturnsErrorForUndeclaredStructType(t *testing.T) {
	_, err := Generate(loadFixture(t, "unknown_struct.src.go"), Options{HasCopyFunctions: true})
	if err == nil {
		t.Fatal("Generate accepted a field of an undeclared struct type; want an error")
	}
	want := "Broken.Missing: type Absent is not declared in the source"
	if err.Error() != want {
		t.Errorf("error does not name the struct, the field and the undeclared type:\n got %s\nwant %s", err, want)
	}
}

func TestGenerateNamesStructFieldTypeAndReasonForUnsupportedField(t *testing.T) {
	cases := []struct {
		field string
		want  string
	}{
		{"*timestamppb.Timestamp", "Holder.Field: type timestamppb.Timestamp is declared in another package; supported types are those declared in the source and structpb.Struct/Value"},
		{"[4]byte", "Holder.Field: type [4]byte is a fixed-length array; only slices are supported"},
		{"chan int", "Holder.Field: type chan int is a channel; channels are not supported"},
		{"func()", "Holder.Field: type func() is a function; functions are not supported"},
		{"interface{}", "Holder.Field: type interface{} is an interface not declared in the source; a oneof must be an interface declared in the source"},
		{"*Absent", "Holder.Field: type Absent is not declared in the source"},
		{"isHolder_Missing", "Holder.Field: type isHolder_Missing is not declared in the source"},
		{"Tags", "Holder.Field: type Tags is declared as []string; supported declarations are struct, interface and named scalar types"},
		{"[]*timestamppb.Timestamp", "Holder.Field: type timestamppb.Timestamp is declared in another package; supported types are those declared in the source and structpb.Struct/Value"},
		{"map[string]chan int", "Holder.Field: type chan int is a channel; channels are not supported"},
		{"map[string][]*Absent", "Holder.Field: type Absent is not declared in the source"},
		{"map[Segment]int32", "Holder.Field: map key type Segment is not a scalar; map keys must be string, bool or a predeclared integer type, as in protobuf"},
		{"map[*Segment]string", "Holder.Field: map key type *Segment is not a scalar; map keys must be string, bool or a predeclared integer type, as in protobuf"},
		{"map[float32]int32", "Holder.Field: map key type float32 is a floating-point type; map keys must be string, bool or a predeclared integer type, as in protobuf"},
		{"map[float64]*Segment", "Holder.Field: map key type float64 is a floating-point type; map keys must be string, bool or a predeclared integer type, as in protobuf"},
		{"map[Name]int32", "Holder.Field: map key type Name is a named type; map keys must be string, bool or a predeclared integer type, as in protobuf"},
		{"map[Status]*Segment", "Holder.Field: map key type Status is a named type; map keys must be string, bool or a predeclared integer type, as in protobuf"},
		{"[]map[Status]string", "Holder.Field: map key type Status is a named type; map keys must be string, bool or a predeclared integer type, as in protobuf"},
		{"map[chan int]string", "Holder.Field: type chan int is a channel; channels are not supported"},
		{"struct{ Id string }", "Holder.Field: type struct{Id string} is not supported"},
	}

	for _, c := range cases {
		t.Run(c.field, func(t *testing.T) {
			_, err := Generate(fmt.Appendf(nil, shapeSourceTemplate, shapeSourceImports, c.field), Options{HasCopyFunctions: true})
			if err == nil {
				t.Fatalf("Generate accepted a field of type %s; want an error", c.field)
			}
			if err.Error() != c.want {
				t.Errorf("error for a field of type %s:\n got %s\nwant %s", c.field, err, c.want)
			}
		})
	}
}

func TestGenerateNamesFirstUnsupportedFieldInRegistryOrder(t *testing.T) {
	src := []byte(`package fixture

type Zeta struct {
	Early chan int
}

type Mid struct {
	Feed chan string
}

type Alpha struct {
	Name  string
	Zed   func()
	Abc   chan int
}
`)
	want := "Alpha.Zed: type func() is a function; functions are not supported"
	for range 20 {
		_, err := Generate(src, Options{HasCopyFunctions: true})
		if err == nil {
			t.Fatal("Generate accepted structs with unsupported fields; want an error")
		}
		if err.Error() != want {
			t.Fatalf("error does not name the first unsupported field in registry order:\n got %s\nwant %s", err, want)
		}
	}
}

func TestSourceAcceptsStructpbUnderAnyImportAlias(t *testing.T) {
	cases := []struct {
		imports string
		alias   string
	}{
		{`"google.golang.org/protobuf/types/known/structpb"`, "structpb"},
		{`spb "google.golang.org/protobuf/types/known/structpb"`, "spb"},
		{`structpb "github.com/golang/protobuf/ptypes/struct"`, "structpb"},
		{`pbstruct "github.com/golang/protobuf/ptypes/struct"`, "pbstruct"},
	}

	for _, c := range cases {
		t.Run(c.imports, func(t *testing.T) {
			src := fmt.Appendf(nil, `package fixture

import (
	%[1]s
)

type Holder struct {
	Struct *%[2]s.Struct
	Value  *%[2]s.Value
	Values []*%[2]s.Value
	ByKey  map[string]*%[2]s.Struct
}
`, c.imports, c.alias)
			if _, err := Generate(src, Options{HasCopyFunctions: true}); err != nil {
				t.Errorf("source importing %s was rejected: %v", c.imports, err)
			}
		})
	}
}

func TestGenerateIgnoresUnexportedFieldsOfUnsupportedTypes(t *testing.T) {
	src := []byte(`package fixture

import (
	protoimpl "google.golang.org/protobuf/runtime/protoimpl"
)

type Holder struct {
	state         protoimpl.MessageState
	sizeCache     protoimpl.SizeCache
	unknownFields protoimpl.UnknownFields
	done          chan struct{}

	Name string
}
`)
	if _, err := Generate(src, Options{HasCopyFunctions: true}); err != nil {
		t.Errorf("Generate rejected a source whose unsupported fields are all unexported: %v", err)
	}
}

func TestPackageGenNeverTerminatesTheProcess(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("list package sources: %v", err)
	}

	fset := token.NewFileSet()
	scanned := 0
	for _, entry := range entries {
		path := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			continue
		}
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		file, err := parser.ParseFile(fset, path, src, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		scanned++

		terminators := terminatingCallsIn(file)
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			call, isBanned := terminators[pkg.Name]
			if !isBanned || !call(sel.Sel.Name) {
				return true
			}
			t.Errorf("%s: %s.%s must not be called inside package gen; return an error to the caller instead",
				fset.Position(sel.Pos()), pkg.Name, sel.Sel.Name)
			return true
		})
	}

	if scanned == 0 {
		t.Fatal("scanned no package sources; the check would pass vacuously")
	}
}

func terminatingCallsIn(file *ast.File) map[string]func(string) bool {
	banned := map[string]func(string) bool{
		"log": func(name string) bool { return strings.HasPrefix(name, "Fatal") },
		"os":  func(name string) bool { return name == "Exit" },
	}

	terminators := make(map[string]func(string) bool, len(banned))
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		match, ok := banned[path]
		if !ok {
			continue
		}
		local := path
		if imp.Name != nil {
			local = imp.Name.Name
		}
		terminators[local] = match
	}
	return terminators
}
