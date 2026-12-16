package gen

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const shapeSourceImports = `structpb "github.com/golang/protobuf/ptypes/struct"
timestamppb "google.golang.org/protobuf/types/known/timestamppb"`

const shapeSourceTemplate = `package fixture

import (
%s
)

type Holder struct {
	Field %s
}

type Segment struct{ Id string }

type Status int32

type Name string

type isHolder_Kind interface{ isHolder_Kind() }

type Channel interface{ isChannel() }

type Tags []string
`

func TestRegistryBuildsFieldShapeFromSource(t *testing.T) {
	cases := []struct {
		field string
		want  fieldShape
	}{
		{"string", scalarShape(reflect.String, "string")},
		{"bool", scalarShape(reflect.Bool, "bool")},
		{"int32", scalarShape(reflect.Int32, "int32")},
		{"int64", scalarShape(reflect.Int64, "int64")},
		{"uint32", scalarShape(reflect.Uint32, "uint32")},
		{"uint64", scalarShape(reflect.Uint64, "uint64")},
		{"float32", scalarShape(reflect.Float32, "float32")},
		{"float64", scalarShape(reflect.Float64, "float64")},
		{"Status", scalarShape(reflect.Int32, "Status")},
		{"*Status", pointerShape(scalarShape(reflect.Int32, "Status"))},
		{"[]byte", fieldShape{kind: shapeBytes}},
		{"[]uint8", fieldShape{kind: shapeBytes}},
		{"*[]byte", pointerShape(fieldShape{kind: shapeBytes})},
		{"[][]byte", sliceShape(fieldShape{kind: shapeBytes})},
		{"Segment", messageShape("Segment")},
		{"*Segment", pointerShape(messageShape("Segment"))},
		{"[]string", sliceShape(scalarShape(reflect.String, "string"))},
		{"[]Status", sliceShape(scalarShape(reflect.Int32, "Status"))},
		{"[]*Segment", sliceShape(pointerShape(messageShape("Segment")))},
		{"map[string]string", mapShape(scalarShape(reflect.String, "string"), scalarShape(reflect.String, "string"))},
		{"map[int32]*Segment", mapShape(scalarShape(reflect.Int32, "int32"), pointerShape(messageShape("Segment")))},
		{"map[uint32][]byte", mapShape(scalarShape(reflect.Uint32, "uint32"), fieldShape{kind: shapeBytes})},
		{"isHolder_Kind", oneofShape("isHolder_Kind")},
		{"Channel", oneofShape("Channel")},
		{"isHolder_Missing", unsupportedShape("type isHolder_Missing is not declared in the source")},
		{"*Absent", pointerShape(unsupportedShape("type Absent is not declared in the source"))},
		{"*timestamppb.Timestamp", pointerShape(unsupportedShape("type timestamppb.Timestamp is declared in another package; supported types are those declared in the source and structpb.Struct/Value"))},
		{"*structpb.ListValue", pointerShape(unsupportedShape("type structpb.ListValue is declared in another package; supported types are those declared in the source and structpb.Struct/Value"))},
		{"[4]byte", unsupportedShape("type [4]byte is a fixed-length array; only slices are supported")},
		{"chan int", unsupportedShape("type chan int is a channel; channels are not supported")},
		{"func()", unsupportedShape("type func() is a function; functions are not supported")},
		{"interface{}", unsupportedShape("type interface{} is an interface not declared in the source; a oneof must be an interface declared in the source")},
		{"Tags", unsupportedShape("type Tags is declared as []string; supported declarations are struct, interface and named scalar types")},
		{"[]chan int", sliceShape(unsupportedShape("type chan int is a channel; channels are not supported"))},
		{"map[bool]*Segment", mapShape(scalarShape(reflect.Bool, "bool"), pointerShape(messageShape("Segment")))},
		{"map[byte]string", mapShape(scalarShape(reflect.Uint8, "byte"), scalarShape(reflect.String, "string"))},
		{"map[Segment]int32", mapShape(unsupportedShape("map key type Segment is not a scalar; map keys must be string, bool or a predeclared integer type, as in protobuf"), scalarShape(reflect.Int32, "int32"))},
		{"map[float64]string", mapShape(unsupportedShape("map key type float64 is a floating-point type; map keys must be string, bool or a predeclared integer type, as in protobuf"), scalarShape(reflect.String, "string"))},
		{"map[Name]int32", mapShape(unsupportedShape("map key type Name is a named type; map keys must be string, bool or a predeclared integer type, as in protobuf"), scalarShape(reflect.Int32, "int32"))},
	}

	for _, c := range cases {
		t.Run(c.field, func(t *testing.T) {
			got := holderFieldShape(t, shapeSourceImports, c.field)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("shape of %s:\n got %s\nwant %s", c.field, describeShape(got), describeShape(c.want))
			}
		})
	}
}

func TestRegistryRecognisesStructpbByImportPathNotAlias(t *testing.T) {
	cases := []struct {
		name    string
		imports string
		field   string
		want    fieldShape
	}{
		{
			name:    "legacy path under its usual alias",
			imports: `structpb "github.com/golang/protobuf/ptypes/struct"`,
			field:   "*structpb.Struct",
			want:    pointerShape(structpbShape("Struct")),
		},
		{
			name:    "legacy path under another alias",
			imports: `pbstruct "github.com/golang/protobuf/ptypes/struct"`,
			field:   "*pbstruct.Value",
			want:    pointerShape(structpbShape("Value")),
		},
		{
			name:    "known path without alias",
			imports: `"google.golang.org/protobuf/types/known/structpb"`,
			field:   "[]*structpb.Value",
			want:    sliceShape(pointerShape(structpbShape("Value"))),
		},
		{
			name:    "known path under another alias",
			imports: `spb "google.golang.org/protobuf/types/known/structpb"`,
			field:   "map[string]*spb.Struct",
			want:    mapShape(scalarShape(reflect.String, "string"), pointerShape(structpbShape("Struct"))),
		},
		{
			name:    "foreign path under the structpb alias",
			imports: `structpb "example.com/fake/structpb"`,
			field:   "*structpb.Struct",
			want:    pointerShape(unsupportedShape("type structpb.Struct is declared in another package; supported types are those declared in the source and structpb.Struct/Value")),
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := holderFieldShape(t, c.imports, c.field)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("shape of %s with import %s:\n got %s\nwant %s", c.field, c.imports, describeShape(got), describeShape(c.want))
			}
		})
	}
}

func holderFieldShape(t *testing.T, imports, fieldType string) fieldShape {
	t.Helper()
	reg, err := buildRegistryFromAST(fmt.Appendf(nil, shapeSourceTemplate, imports, fieldType))
	if err != nil {
		t.Fatalf("buildRegistryFromAST: %v", err)
	}
	fi, ok := reg.structByName("Holder").firstField()
	if !ok {
		t.Fatal("Holder has no field")
	}
	return fi.shape
}

func scalarShape(kind reflect.Kind, typeName string) fieldShape {
	return fieldShape{kind: shapeScalar, scalar: kind, typeName: typeName}
}

func messageShape(typeName string) fieldShape {
	return fieldShape{kind: shapeMessage, typeName: typeName}
}

func structpbShape(typeName string) fieldShape {
	return fieldShape{kind: shapeStructpb, typeName: typeName}
}

func unsupportedShape(reason string) fieldShape {
	return fieldShape{kind: shapeUnsupported, reason: reason}
}

func oneofShape(typeName string) fieldShape {
	return fieldShape{kind: shapeOneof, typeName: typeName}
}

func pointerShape(target fieldShape) fieldShape {
	return fieldShape{kind: shapePointer, elem: &target}
}

func sliceShape(elem fieldShape) fieldShape {
	return fieldShape{kind: shapeSlice, elem: &elem}
}

func mapShape(key, value fieldShape) fieldShape {
	return fieldShape{kind: shapeMap, key: &key, elem: &value}
}

func describeShape(s fieldShape) string {
	var b strings.Builder
	writeShape(&b, s)
	return b.String()
}

func writeShape(b *strings.Builder, s fieldShape) {
	switch s.kind {
	case shapeScalar:
		fmt.Fprintf(b, "scalar(%s %s)", s.scalar, s.typeName)
	case shapeBytes:
		b.WriteString("bytes")
	case shapeMessage:
		fmt.Fprintf(b, "message(%s)", s.typeName)
	case shapeStructpb:
		fmt.Fprintf(b, "structpb(%s)", s.typeName)
	case shapeOneof:
		fmt.Fprintf(b, "oneof(%s)", s.typeName)
	case shapeUnsupported:
		fmt.Fprintf(b, "unsupported(%q)", s.reason)
	case shapePointer:
		b.WriteString("pointer(")
		writeShape(b, *s.elem)
		b.WriteString(")")
	case shapeSlice:
		b.WriteString("slice(")
		writeShape(b, *s.elem)
		b.WriteString(")")
	case shapeMap:
		b.WriteString("map(")
		writeShape(b, *s.key)
		b.WriteString(" -> ")
		writeShape(b, *s.elem)
		b.WriteString(")")
	default:
		fmt.Fprintf(b, "%#v", s)
	}
}
