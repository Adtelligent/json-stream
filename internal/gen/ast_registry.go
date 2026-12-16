package gen

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"iter"
	"maps"
	"reflect"
	"slices"
	"strings"
)

type fieldInfo struct {
	name  string
	tag   reflect.StructTag
	shape fieldShape
}

type structInfo struct {
	name   string
	fields []fieldInfo
}

func (s *structInfo) fieldsInOrder() iter.Seq[fieldInfo] {
	return slices.Values(s.fields)
}

func (s *structInfo) firstField() (fieldInfo, bool) {
	if s == nil || len(s.fields) == 0 {
		return fieldInfo{}, false
	}
	return s.fields[0], true
}

type registry struct {
	packageName string
	structs     map[string]*structInfo
	structOrder []string
	oneofs      map[string]oneofInfo
	oneofOrder  []string
	variants    map[string]struct{}
}

func (r *registry) structNames() iter.Seq[string] {
	return slices.Values(r.structOrder)
}

func (r *registry) structByName(name string) *structInfo {
	return r.structs[name]
}

func (r *registry) fieldsInOrder() iter.Seq2[string, fieldInfo] {
	return func(yield func(string, fieldInfo) bool) {
		for _, structName := range r.structOrder {
			for _, fi := range r.structs[structName].fields {
				if !yield(structName, fi) {
					return
				}
			}
		}
	}
}

type oneofVariant struct {
	wrapper  string
	value    fieldInfo
	jsonName string
	hasValue bool
}

type oneofInfo struct {
	iface    string
	variants []oneofVariant
}

func (o oneofInfo) variantsInOrder() iter.Seq2[int, oneofVariant] {
	return slices.All(o.variants)
}

func (r *registry) oneofOf(iface string) oneofInfo {
	return r.oneofs[iface]
}

func (r *registry) oneofsInOrder() iter.Seq[oneofInfo] {
	return func(yield func(oneofInfo) bool) {
		for _, iface := range r.oneofOrder {
			if !yield(r.oneofs[iface]) {
				return
			}
		}
	}
}

func (r *registry) isVariant(structName string) bool {
	_, ok := r.variants[structName]
	return ok
}

func buildRegistryFromAST(src []byte) (*registry, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, 0)
	if err != nil {
		return nil, fmt.Errorf("parse error: %w", err)
	}

	reg := &registry{
		packageName: f.Name.Name,
		structs:     make(map[string]*structInfo),
		oneofs:      make(map[string]oneofInfo),
		variants:    make(map[string]struct{}),
	}
	shapes := newShapeBuilder(f)

	for _, decl := range f.Decls {
		genDecl, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range genDecl.Specs {
			typeSpec, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			structType, ok := typeSpec.Type.(*ast.StructType)
			if !ok {
				continue
			}
			si := &structInfo{name: typeSpec.Name.Name}
			for _, field := range structType.Fields.List {
				if len(field.Names) == 0 {
					continue
				}
				name := field.Names[0].Name
				if !ast.IsExported(name) {
					continue
				}
				tag := ""
				if field.Tag != nil {
					tag = strings.Trim(field.Tag.Value, "`")
				}
				si.fields = append(si.fields, fieldInfo{
					name:  name,
					tag:   reflect.StructTag(tag),
					shape: shapes.shapeOf(field.Type),
				})
			}
			reg.structs[si.name] = si
		}
	}
	reg.structOrder = slices.Sorted(maps.Keys(reg.structs))

	type receiverMethod struct {
		recv   string
		method string
	}
	receiversByMethod := make(map[string][]string, len(f.Decls))
	seenReceiverMethod := make(map[receiverMethod]struct{}, len(f.Decls))
	for _, decl := range f.Decls {
		funcDecl, ok := decl.(*ast.FuncDecl)
		if !ok || funcDecl.Recv == nil || len(funcDecl.Recv.List) == 0 {
			continue
		}
		recv := funcDecl.Recv.List[0].Type
		var recvName string
		switch t := recv.(type) {
		case *ast.StarExpr:
			if ident, ok := t.X.(*ast.Ident); ok {
				recvName = ident.Name
			}
		case *ast.Ident:
			recvName = t.Name
		}
		if recvName == "" {
			continue
		}
		rm := receiverMethod{recv: recvName, method: funcDecl.Name.Name}
		if _, ok := seenReceiverMethod[rm]; ok {
			continue
		}
		seenReceiverMethod[rm] = struct{}{}
		receiversByMethod[rm.method] = append(receiversByMethod[rm.method], rm.recv)
	}

	for _, structName := range reg.structOrder {
		for _, fi := range reg.structs[structName].fields {
			if fi.shape.kind != shapeOneof {
				continue
			}
			iface := fi.shape.typeName
			if _, ok := reg.oneofs[iface]; ok {
				continue
			}
			wrappers := receiversByMethod[iface]
			slices.Sort(wrappers)
			oneof := oneofInfo{iface: iface, variants: make([]oneofVariant, 0, len(wrappers))}
			for _, wrapper := range wrappers {
				variant := oneofVariant{wrapper: wrapper}
				if value, ok := reg.structs[wrapper].firstField(); ok {
					variant.value, variant.jsonName, variant.hasValue = value, getJsonName(value), true
				}
				oneof.variants = append(oneof.variants, variant)
				reg.variants[wrapper] = struct{}{}
			}
			reg.oneofs[iface] = oneof
			reg.oneofOrder = append(reg.oneofOrder, iface)
		}
	}

	return reg, nil
}
