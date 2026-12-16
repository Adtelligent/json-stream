package gen

import (
	"fmt"
	"go/ast"
	"go/types"
	"reflect"
	"strconv"
)

type shapeKind uint8

const (
	shapeUnsupported shapeKind = iota
	shapeScalar
	shapeBytes
	shapeMessage
	shapeStructpb
	shapeOneof
	shapePointer
	shapeSlice
	shapeMap
)

type fieldShape struct {
	kind     shapeKind
	scalar   reflect.Kind
	typeName string
	reason   string
	key      *fieldShape
	elem     *fieldShape
}

var predeclaredScalarKinds = map[string]reflect.Kind{
	"string":  reflect.String,
	"bool":    reflect.Bool,
	"int":     reflect.Int,
	"int8":    reflect.Int8,
	"int16":   reflect.Int16,
	"int32":   reflect.Int32,
	"int64":   reflect.Int64,
	"uint":    reflect.Uint,
	"uint8":   reflect.Uint8,
	"uint16":  reflect.Uint16,
	"uint32":  reflect.Uint32,
	"uint64":  reflect.Uint64,
	"float32": reflect.Float32,
	"float64": reflect.Float64,
	"byte":    reflect.Uint8,
	"rune":    reflect.Int32,
}

var structpbImportPaths = map[string]struct{}{
	"google.golang.org/protobuf/types/known/structpb": {},
	"github.com/golang/protobuf/ptypes/struct":        {},
}

type shapeBuilder struct {
	declared      map[string]fieldShape
	structpbNames map[string]struct{}
}

func newShapeBuilder(f *ast.File) shapeBuilder {
	b := shapeBuilder{
		declared:      make(map[string]fieldShape),
		structpbNames: make(map[string]struct{}),
	}
	for _, imp := range f.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			continue
		}
		if _, ok := structpbImportPaths[path]; !ok {
			continue
		}
		name := "structpb"
		if imp.Name != nil {
			name = imp.Name.Name
		}
		b.structpbNames[name] = struct{}{}
	}
	for _, decl := range f.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range genDecl.Specs {
			if typeSpec, ok := spec.(*ast.TypeSpec); ok {
				b.declared[typeSpec.Name.Name] = declaredShape(typeSpec)
			}
		}
	}
	return b
}

func declaredShape(spec *ast.TypeSpec) fieldShape {
	name := spec.Name.Name
	switch t := spec.Type.(type) {
	case *ast.StructType:
		return fieldShape{kind: shapeMessage, typeName: name}
	case *ast.InterfaceType:
		return fieldShape{kind: shapeOneof, typeName: name}
	case *ast.Ident:
		if kind, ok := predeclaredScalarKinds[t.Name]; ok {
			return fieldShape{kind: shapeScalar, scalar: kind, typeName: name}
		}
	}
	return unsupportedType(spec.Name, "is declared as "+types.ExprString(spec.Type)+"; supported declarations are struct, interface and named scalar types")
}

func (b shapeBuilder) shapeOf(expr ast.Expr) fieldShape {
	switch t := expr.(type) {
	case *ast.Ident:
		if shape, ok := b.declared[t.Name]; ok {
			return shape
		}
		if kind, ok := predeclaredScalarKinds[t.Name]; ok {
			return fieldShape{kind: shapeScalar, scalar: kind, typeName: t.Name}
		}
		return unsupportedType(expr, "is not declared in the source")
	case *ast.StarExpr:
		target := b.shapeOf(t.X)
		return fieldShape{kind: shapePointer, elem: &target}
	case *ast.ArrayType:
		if t.Len != nil {
			return unsupportedType(expr, "is a fixed-length array; only slices are supported")
		}
		elem := b.shapeOf(t.Elt)
		if elem.kind == shapeScalar && (elem.typeName == "byte" || elem.typeName == "uint8") {
			return fieldShape{kind: shapeBytes}
		}
		return fieldShape{kind: shapeSlice, elem: &elem}
	case *ast.MapType:
		key, value := b.mapKeyShapeOf(t.Key), b.shapeOf(t.Value)
		return fieldShape{kind: shapeMap, key: &key, elem: &value}
	case *ast.SelectorExpr:
		if b.isStructpb(t) {
			return fieldShape{kind: shapeStructpb, typeName: t.Sel.Name}
		}
		return unsupportedType(expr, "is declared in another package; supported types are those declared in the source and structpb.Struct/Value")
	case *ast.ChanType:
		return unsupportedType(expr, "is a channel; channels are not supported")
	case *ast.FuncType:
		return unsupportedType(expr, "is a function; functions are not supported")
	case *ast.InterfaceType:
		return unsupportedType(expr, "is an interface not declared in the source; a oneof must be an interface declared in the source")
	}
	return unsupportedType(expr, "is not supported")
}

func (b shapeBuilder) mapKeyShapeOf(expr ast.Expr) fieldShape {
	key := b.shapeOf(expr)
	switch {
	case key.kind == shapeUnsupported:
		return key
	case key.kind != shapeScalar:
		return unsupportedMapKey(expr, "is not a scalar")
	case key.scalar == reflect.Float32 || key.scalar == reflect.Float64:
		return unsupportedMapKey(expr, "is a floating-point type")
	}
	if _, isNamed := b.declared[key.typeName]; isNamed {
		return unsupportedMapKey(expr, "is a named type")
	}
	return key
}

func unsupportedMapKey(expr ast.Expr, cause string) fieldShape {
	return fieldShape{kind: shapeUnsupported, reason: fmt.Sprintf("map key type %s %s; map keys must be string, bool or a predeclared integer type, as in protobuf", types.ExprString(expr), cause)}
}

func (b shapeBuilder) isStructpb(sel *ast.SelectorExpr) bool {
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	if _, ok := b.structpbNames[pkg.Name]; !ok {
		return false
	}
	return sel.Sel.Name == "Struct" || sel.Sel.Name == "Value"
}

func unsupportedType(expr ast.Expr, cause string) fieldShape {
	return fieldShape{kind: shapeUnsupported, reason: fmt.Sprintf("type %s %s", types.ExprString(expr), cause)}
}

func (s *fieldShape) unsupportedReason() (string, bool) {
	if s == nil {
		return "", false
	}
	if s.kind == shapeUnsupported {
		return s.reason, true
	}
	if reason, ok := s.key.unsupportedReason(); ok {
		return reason, true
	}
	return s.elem.unsupportedReason()
}

func (r *registry) rejectUnsupportedFields() error {
	for structName, fi := range r.fieldsInOrder() {
		if reason, ok := fi.shape.unsupportedReason(); ok {
			return fmt.Errorf("%s.%s: %s", structName, fi.name, reason)
		}
	}
	return nil
}

func (s fieldShape) isStringScalar() bool {
	return s.kind == shapeScalar && s.scalar == reflect.String
}

func (s fieldShape) isNumberScalar() bool {
	if s.kind != shapeScalar {
		return false
	}
	switch s.scalar {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	}
	return false
}

func (s fieldShape) isMessagePointer() bool {
	return s.kind == shapePointer && s.elem.kind == shapeMessage
}

func (s fieldShape) isStructpbPointer() bool {
	return s.kind == shapePointer && s.elem.kind == shapeStructpb
}

func (s fieldShape) isStructpbStructPointer() bool {
	return s.isStructpbPointer() && s.elem.typeName == "Struct"
}

func (s fieldShape) holdsByteSlice() bool {
	if s.kind == shapePointer {
		s = *s.elem
	}
	return s.kind == shapeBytes
}

func (s fieldShape) isUnsignedScalar() bool {
	if s.kind != shapeScalar {
		return false
	}
	switch s.scalar {
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return true
	}
	return false
}

func (s fieldShape) integerBits() int {
	switch s.scalar {
	case reflect.Int8, reflect.Uint8:
		return 8
	case reflect.Int16, reflect.Uint16:
		return 16
	case reflect.Int32, reflect.Uint32:
		return 32
	case reflect.Int64, reflect.Uint64:
		return 64
	}
	return 0
}
