package gen

import (
	"bytes"
	"fmt"
	"reflect"
	"strings"
)

func (f *srcFile) getCopyFromImplementation(structureName string, si *structInfo) ([]byte, error) {
	var result bytes.Buffer
	var template string
	isVariant := f.registry.isVariant(structureName)

	for field := range si.fieldsInOrder() {
		shape := field.shape
		switch shape.kind {
		case shapeMessage:
			template = fmt.Sprintf("\tdst.%[1]s = *src.%[1]s.copy(redefiner, append(wildcardPath, []byte(\".%[1]s\")...))\n", field.name)
		case shapeMap:
			mapType := goTypeOfShape(shape)
			switch elem := *shape.elem; {
			case elem.isStructpbPointer():
				template = shareSubtreeOr(field.name, fmt.Sprintf(mapOfPointerCopyTemplate, field.name, mapType, pointerCopyOf(elem, "v", field.name)))
			case elem.isMessagePointer():
				template = fmt.Sprintf(mapOfPointerCopyTemplate, field.name, mapType, pointerCopyOf(elem, "v", field.name))
			default:
				template = fmt.Sprintf(mapCopyTemplate, field.name, mapType)
			}
		case shapeSlice:
			if elem := *shape.elem; elem.isMessagePointer() || elem.isStructpbPointer() {
				template = shareSubtreeOr(field.name, fmt.Sprintf(sliceOfPointerCopyTemplate, field.name, pointerCopyOf(elem, "d", field.name)))
			} else {
				template = fmt.Sprintf(sliceCopyTemplate, field.name)
			}
		case shapeBytes:
			template = fmt.Sprintf(sliceCopyTemplate, field.name)
		case shapePointer:
			switch shape.elem.kind {
			case shapeStructpb:
				template = fmt.Sprintf(structpbCopyTemplate, field.name, goTypeOfShape(*shape.elem))
			case shapeMessage:
				if isVariant {
					template = fmt.Sprintf(variantPointerCopyTemplate, field.name)
				} else {
					template = fmt.Sprintf(pointerCopyTemplate, field.name)
				}
			default:
				template = fmt.Sprintf("\tdst.%s = src.%s\n", field.name, field.name)
			}
		case shapeOneof:
			var held, filled bytes.Buffer
			for i, variant := range f.registry.oneofOf(shape.typeName).variantsInOrder() {
				if variant.hasValue {
					innerField := variant.value
					nilCheck := ""
					if innerField.shape.kind == shapePointer || innerField.shape.kind == shapeOneof {
						nilCheck = fmt.Sprintf(" && v%d.%s != nil", i, innerField.name)
					}

					// The redefiner is handed a destination of the same type as the
					// source — the wrapper's inner field, not the oneof interface —
					// so writing to it is type-safe. The new wrapper is only attached
					// when the redefiner says it wrote something; on RedefineDrop the
					// oneof is left empty. RedefineCreate keeps the member: the oneof
					// holds it, so there is nothing to create.
					held.WriteString(fmt.Sprintf(`if v%[1]d, ok := src.%[2]s.(*%[3]s); ok%[6]s {
			w%[1]d := &%[3]s{}
			switch redefiner.Redefine("%[5]s.%[4]s", wildcardPath, []byte("%[4]s"), unsafe.Pointer(&v%[1]d.%[4]s), unsafe.Pointer(&w%[1]d.%[4]s)) {
			case RedefineKeep, RedefineCreate:
				dst.%[2]s = v%[1]d.copy(redefiner, append(wildcardPath, []byte(".%[4]s")...))
			case RedefineSet:
				dst.%[2]s = w%[1]d
			}
		} else `, i, field.name, variant.wrapper, innerField.name, structureName, nilCheck))
					filled.WriteString(fillVariant(i, field.name, structureName, variant))
				} else {
					held.WriteString(fmt.Sprintf(`if v%[1]d, ok := src.%[2]s.(*%[3]s); ok {
			dst.%[2]s = v%[1]d.copy(redefiner, wildcardPath)
		} else `, i, field.name, variant.wrapper))
				}
			}
			if filled.Len() == 0 {
				template = fmt.Sprintf(interfaceCopyTemplate, field.name, held.Bytes())
			} else {
				template = fmt.Sprintf(interfaceFillTemplate, field.name, held.Bytes(), filled.Bytes())
			}
			result.WriteString(template)
			continue
		default:
			template = fmt.Sprintf("\tdst.%s = src.%s\n", field.name, field.name)
		}

		if isVariant {
			result.WriteString(template)
		} else {
			result.WriteString(wrapCpTemplateWithRedefiner(structureName, template, field))
		}
	}
	return result.Bytes(), nil
}

func wrapCpTemplateWithRedefiner(className string, template string, field fieldInfo) string {
	indentedTemplate := indentLines(template, "\t")
	redefine := fmt.Sprintf("redefiner.Redefine(\"%[2]s.%[1]s\", wildcardPath, []byte(\"%[1]s\"), unsafe.Pointer(&src.%[1]s), unsafe.Pointer(&dst.%[1]s))", field.name, className)
	switch {
	case field.shape.isMessagePointer():
		return fmt.Sprintf(pointerRedefineTemplate, redefine, indentedTemplate, field.name, field.shape.elem.typeName)
	case field.shape.kind == shapeMessage:
		return fmt.Sprintf("\tif result := %s; result == RedefineKeep || result == RedefineCreate {\n%s\t}\n", redefine, indentedTemplate)
	}
	// RedefineSet and RedefineDrop both mean "do not copy": dst starts out zeroed, and
	// a redefiner that returned RedefineSet has already written its replacement.
	return fmt.Sprintf("\tif %s == RedefineKeep {\n%s\t}\n", redefine, indentedTemplate)
}

// fillVariant writes the case of one member of a oneof that holds nothing: the member the
// redefiner picks is copied as if the oneof held it with its zero value, an empty message
// for a message. The redefiner is then asked about it as about a member that is there.
func fillVariant(i int, fieldName, structureName string, variant oneofVariant) string {
	member := variant.value
	attach := fmt.Sprintf("dst.%s = w%d", fieldName, i)

	var cases string
	switch {
	case member.shape.isMessagePointer():
		cases = fmt.Sprintf(`			case RedefineKeep, RedefineCreate:
				w%[1]d.%[2]s = empty%[3]s.copy(redefiner, append(wildcardPath, []byte(".%[2]s")...))
				%[4]s
			case RedefineSet:
				%[4]s
`, i, member.name, member.shape.elem.typeName, attach)
	case member.shape.kind == shapePointer || member.shape.kind == shapeOneof:
		// Nil is not a value the oneof can hold: only what the redefiner writes fills it.
		cases = fmt.Sprintf("\t\t\tcase RedefineSet:\n\t\t\t\t%s\n", attach)
	default:
		cases = fmt.Sprintf("\t\t\tcase RedefineKeep, RedefineCreate, RedefineSet:\n\t\t\t\t%s\n", attach)
	}

	return fmt.Sprintf(`		case filler.FillOneof(wildcardPath, []byte("%[2]s")):
			w%[1]d := &%[3]s{}
			switch redefiner.Redefine("%[4]s.%[2]s", wildcardPath, []byte("%[2]s"), unsafe.Pointer(&empty%[3]s.%[2]s), unsafe.Pointer(&w%[1]d.%[2]s)) {
%[5]s			}
`, i, member.name, variant.wrapper, structureName, cases)
}

func indentLines(s, prefix string) string {
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = prefix + line
		}
	}
	return strings.Join(lines, "\n")
}

func generateCopyFunction(className, copyFunction string, isVariant bool) string {
	result := strings.ReplaceAll(copyFromTemplate, "{className}", className)
	result = strings.ReplaceAll(result, "{copyFunction}", copyFunction)
	result = strings.ReplaceAll(result, "{copyFromBody}", buildCopyFromBody(className, copyFunction, isVariant))
	return result
}

func buildCopyFromBody(className, copyFunction string, isVariant bool) string {
	if strings.TrimSpace(copyFunction) == "" && !isVariant {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("\tinitPath := getSliceByte()\n")
	sb.WriteString("\tdefer func() {\n\t\tputSliceByte(initPath)\n\t}()\n")
	sb.WriteString(fmt.Sprintf("\twildcardPath := append(initPath, []byte(\"%s\")...)\n", className))
	sb.WriteString("\tredefiner := DefaultFieldsRedefiner\n")
	if isVariant {
		sb.WriteString("\t_ = redefiner\n\t_ = wildcardPath\n")
	}
	sb.WriteString(copyFunction)
	return sb.String()
}

func generateMarshalJsonFile(className string) string {
	qtcName := generateQtcName(className)
	result := strings.ReplaceAll(marshalJsonTemplate, "{className}", className)
	result = strings.ReplaceAll(result, "{qtcName}", qtcName)
	return result
}

func generateQtcName(className string) string {
	return strings.ToLower(className[:1]) + className[1:] + "JSON"
}

func (f *srcFile) getFilterImplementation(structureName string, si *structInfo) ([]byte, error) {
	var result bytes.Buffer
	var template string
	isVariant := f.registry.isVariant(structureName)

	for field := range si.fieldsInOrder() {
		shape := field.shape
		switch {
		case shape.kind == shapeMessage:
			template = fmt.Sprintf("\tobj.%[1]s.filter(modifier, append(path, []byte(\".%[1]s\")...))\n", field.name)
		case shape.isMessagePointer():
			template = fmt.Sprintf(filterPtrStructTemplate, field.name)
		case shape.isStructpbStructPointer():
			template = fmt.Sprintf(filterStructpbTemplate, field.name)
		case shape.kind == shapeSlice && shape.elem.isMessagePointer():
			// slice of pointer to struct
			template = fmt.Sprintf(filterSliceStructTemplate, field.name)
		case (shape.kind == shapeSlice || shape.kind == shapeMap) && shape.elem.isStructpbStructPointer():
			template = fmt.Sprintf(filterStructpbCollectionTemplate, field.name)
		case shape.kind == shapeMap && shape.elem.isMessagePointer():
			template = fmt.Sprintf(filterMapStructTemplate, field.name)
		default:
			template = fmt.Sprintf(filterSimpleTemplate, field.name)
		}

		if isVariant {
			result.WriteString(template)
		} else {
			result.WriteString(wrapFilterTemplateWithModifier(structureName, template, field))
		}
	}
	return result.Bytes(), nil
}

func wrapFilterTemplateWithModifier(className string, template string, field fieldInfo) string {
	indentedTemplate := indentLines(template, "\t")
	drop := fmt.Sprintf(`ZeroValue(unsafe.Pointer(&obj.%[1]s), GetType("%[2]s.%[1]s"))`, field.name, className)
	if field.shape.kind == shapeOneof {
		drop = "obj." + field.name + " = nil"
	}
	return fmt.Sprintf(`	if modifier.Keep(path, []byte("%[1]s")) {
%[2]s	} else {
		%[3]s
	}
`, field.name, indentedTemplate, drop)
}

func generateFilterFunction(className, filterFunction string, isVariant bool) string {
	if isVariant {
		filterFunction = "\t_ = modifier\n\t_ = path\n" + filterFunction
	}
	result := strings.ReplaceAll(filterTemplate, "{className}", className)
	result = strings.ReplaceAll(result, "{filterFunction}", filterFunction)
	return result
}

func generateGetValueUnsafePointerMethod(className string, si *structInfo) string {
	var caseEntries []string
	for field := range si.fieldsInOrder() {
		var caseCode string
		fieldCaseHeader := fmt.Sprintf("\tif bytes.Equal(parts[1],[]byte(\"%s\")) {\n", field.name)
		shape := field.shape
		switch shape.kind {
		case shapeOneof:
			continue
		case shapeMessage:
			caseCode = fmt.Sprintf(structGetValueTemplate, field.name)
		case shapePointer:
			if shape.isMessagePointer() {
				caseCode = fmt.Sprintf(ptrStructGetValueTemplate, field.name)
			} else {
				caseCode = fmt.Sprintf(ptrGetValueTemplate, field.name)
			}
		case shapeSlice:
			if shape.elem.isMessagePointer() {
				// slice of pointer to struct
				caseCode = fmt.Sprintf(sliceStructGetValueTemplate, field.name)
			} else {
				caseCode = fmt.Sprintf(sliceGetValueTemplate, field.name)
			}
		case shapeBytes:
			caseCode = fmt.Sprintf(sliceGetValueTemplate, field.name)
		case shapeMap:
			key, isMessageValue := *shape.key, shape.elem.isMessagePointer()
			switch {
			case key.isStringScalar() && isMessageValue:
				caseCode = fmt.Sprintf(mapStrStructGetValueTemplate, field.name)
			case key.isStringScalar():
				caseCode = fmt.Sprintf(mapStrGetValueTemplate, field.name)
			case isMessageValue:
				caseCode = fmt.Sprintf(mapParsedKeyStructGetValueTemplate, field.name, key.typeName, parseMapKey(key))
			default:
				caseCode = fmt.Sprintf(mapParsedKeyGetValueTemplate, field.name, key.typeName, parseMapKey(key))
			}
		default:
			caseCode = fmt.Sprintf(defaultGetValueTemplate, field.name)
		}
		caseEntry := fieldCaseHeader + caseCode + "\n\t}\n"
		caseEntries = append(caseEntries, caseEntry)
	}
	mapCases := strings.Join(caseEntries, "\n")
	methodCode := strings.ReplaceAll(getUnsafePointerTemplate, "{cases}", mapCases)
	methodCode = strings.ReplaceAll(methodCode, "{className}", className)
	return methodCode
}

func pointerCopyOf(pointer fieldShape, name, fieldName string) string {
	if pointer.elem.kind == shapeStructpb {
		return fmt.Sprintf("proto.Clone(%s).(%s)", name, goTypeOfShape(pointer))
	}
	return fmt.Sprintf("%s.copy(redefiner, append(wildcardPath, []byte(\".%s\")...))", name, fieldName)
}

func shareSubtreeOr(fieldName, copyTemplate string) string {
	return fmt.Sprintf(shareSubtreeCopyTemplate, fieldName, indentLines(copyTemplate, "\t"))
}

func goTypeOfShape(s fieldShape) string {
	switch s.kind {
	case shapeBytes:
		return "[]byte"
	case shapeStructpb:
		return "structpb." + s.typeName
	case shapePointer:
		return "*" + goTypeOfShape(*s.elem)
	case shapeSlice:
		return "[]" + goTypeOfShape(*s.elem)
	case shapeMap:
		return "map[" + goTypeOfShape(*s.key) + "]" + goTypeOfShape(*s.elem)
	}
	return s.typeName
}

var mapCopyTemplate = `	if len(src.%[1]s) == 0 {
		if len(dst.%[1]s) != 0 {
			dst.%[1]s = make(%[2]s, len(dst.%[1]s))
		}
	} else {
		dst.%[1]s = make(%[2]s, len(src.%[1]s))

		for k, v := range src.%[1]s {
			dst.%[1]s[k] = v
		}
	}
`
var mapOfPointerCopyTemplate = `	if len(src.%[1]s) == 0 {
		if len(dst.%[1]s) != 0 {
			dst.%[1]s = make(%[2]s, len(dst.%[1]s))
		}
	} else {
		dst.%[1]s = make(%[2]s, len(src.%[1]s))
		for k, v := range src.%[1]s {
			if v == nil {
				dst.%[1]s[k] = nil
			} else {
				dst.%[1]s[k] = %[3]s
			}
		}
	}
`

var sliceCopyTemplate = "\tdst.%[1]s = append(dst.%[1]s[:0], src.%[1]s...)\n"

var shareSubtreeCopyTemplate = `	if shareSubtree(redefiner, wildcardPath, []byte("%[1]s")) {
		dst.%[1]s = src.%[1]s
	} else {
%[2]s	}
`

var sliceOfPointerCopyTemplate = `	dst.%[1]s = dst.%[1]s[:0]
	for _, d := range src.%[1]s {
		if d == nil {
			dst.%[1]s = append(dst.%[1]s, nil)
		} else {
			dst.%[1]s = append(dst.%[1]s, %[2]s)
		}
	}
`
var structpbCopyTemplate = `	if src.%[1]s == nil {
		dst.%[1]s = nil
	} else {
		dst.%[1]s = proto.Clone(src.%[1]s).(*%[2]s)
	}
`
var pointerCopyTemplate = `	if src.%[1]s == nil {
		dst.%[1]s = nil
	} else if shareSubtree(redefiner, wildcardPath, []byte("%[1]s")) {
		dst.%[1]s = src.%[1]s
	} else {
		dst.%[1]s = src.%[1]s.copy(redefiner, append(wildcardPath, []byte(".%[1]s")...))
	}
`
var pointerRedefineTemplate = `	switch %[1]s {
	case RedefineKeep:
%[2]s	case RedefineCreate:
		dst.%[3]s = orEmpty(src.%[3]s, &empty%[4]s).copy(redefiner, append(wildcardPath, []byte(".%[3]s")...))
	}
`
var variantPointerCopyTemplate = `	if src.%[1]s != nil {
		dst.%[1]s = src.%[1]s.copy(redefiner, wildcardPath)
	}
`
var interfaceCopyTemplate = `
	if src.%[1]s != nil {
		%[2]s{
			log.Printf("unknown %[1]s %%v", dst.%[1]s)
		}
	}
`
var interfaceFillTemplate = `
	%[2]sif filler, ok := oneofFiller(redefiner); ok {
		switch {
%[3]s		}
	} else if src.%[1]s != nil {
		log.Printf("unknown %[1]s %%v", dst.%[1]s)
	}
`
var copyFromTemplate = `
func (src *{className}) copy(redefiner FieldRedefiner, wildcardPath []byte) *{className} {
    dst := Acquire{className}()
{copyFunction}
    return dst
}

func (src *{className}) Copy() *{className} {
	initPath := getSliceByte()
	defer func() {
		putSliceByte(initPath)
	}()
    return src.copy(DefaultFieldsRedefiner, append(initPath, []byte("{className}")...))
}

func (dst *{className}) CopyFrom(src *{className}) {
{copyFromBody}}

func (src *{className}) CopyWithRedefiner(redefiner FieldRedefiner) *{className} {
	initPath := getSliceByte()
	defer func() {
		putSliceByte(initPath)
	}()
    return src.copy(redefiner, append(initPath, []byte("{className}")...))
}

func Acquire{className}() *{className}  {
	return new({className})
}
`

var getUnsafePointerTemplate = `
func (obj *{className}) GetValueUnsafePointer(pathToField []byte) (unsafe.Pointer, reflect.Type, error) {
	var buf [16][]byte // on the stack; a deeper path moves to the heap
	parts := splitPath(buf[:0], pathToField)
	// getValueUnsafePointer indexes parts[1], so a path naming only the root would
	// panic with index out of range.
	if len(parts) < 2 {
		return nil, nil, fmt.Errorf("path %q names no field", pathToField)
	}
	if !bytes.Equal(parts[0], []byte("{className}")) {
		return nil, nil, fmt.Errorf("incorrect path: %s", parts[0])
	}
	return obj.getValueUnsafePointer(parts)
}

func (obj *{className}) getValueUnsafePointer(parts [][]byte) (unsafe.Pointer, reflect.Type, error) {
{cases}
	return nil, nil, fmt.Errorf("field not found: %s", parts[1])

}
`
var structGetValueTemplate = `			if len(parts) > 2 {
				return obj.%[1]s.getValueUnsafePointer(parts[1:])
			}
			return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil`
var ptrStructGetValueTemplate = `		if obj.%[1]s == nil {
			return nil, nil, errNotSet
		}
		if len(parts) > 2 {
			return obj.%[1]s.getValueUnsafePointer(parts[1:])
		}
		return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil`
var ptrGetValueTemplate = `		if len(parts) > 2 {
			return nil, nil, fmt.Errorf("field %%s is not a nested structure", parts[0])
		}
		if obj.%[1]s == nil {
			return nil, nil, errNotSet
		}
		return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil`
var sliceStructGetValueTemplate = `		if len(parts) < 3 {
			return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil
		}
		index, err := parseIndex(parts[2])
		if err != nil {
			if len(obj.%[1]s) == 0 {
				return nil, nil, errNotSet
			}
			if obj.%[1]s[0] == nil {
				return nil, nil, errNotSet
			}
			return obj.%[1]s[0].getValueUnsafePointer(parts[1:])
		}
		if index < 0 || index >= len(obj.%[1]s) {
			return nil, nil, fmt.Errorf("invalid index for slice %[1]s: %%d", index)
		}
		if obj.%[1]s[index] == nil {
			return nil, nil, errNotSet
		}
		if len(parts) > 3 {
			return obj.%[1]s[index].getValueUnsafePointer(parts[2:])
		}
		return unsafe.Pointer(&obj.%[1]s[index]), GetType("{className}.%[1]s"), nil`
var sliceGetValueTemplate = `		if len(parts) < 3 {
			return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil
		}
		index, err := parseIndex(parts[2])
		if err != nil {
			if len(obj.%[1]s) == 0 {
				return nil, nil, errNotSet
			}
			return unsafe.Pointer(&obj.%[1]s[0]), GetType("{className}.%[1]s"), nil
		}
		if index < 0 || index >= len(obj.%[1]s) {
			return nil, nil, fmt.Errorf("invalid index for slice %[1]s: %%d", index)
		}
		if len(parts) > 3 {
			return nil, nil, fmt.Errorf("field %%s is not a nested structure", parts[0])
		}
		return unsafe.Pointer(&obj.%[1]s[index]), GetType("{className}.%[1]s"), nil`
var mapStrStructGetValueTemplate = `		if len(parts) < 3 {
			return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil
		}
		key := unsafe.String(unsafe.SliceData(parts[2]), len(parts[2]))
		value, ok := obj.%[1]s[key]
		if !ok {
			return nil, nil, fmt.Errorf("key not found in map %[1]s: %%s", key)
		}
		if value == nil {
			return nil, nil, errNotSet
		}
		if len(parts) > 3 {
			return value.getValueUnsafePointer(parts[2:])
		}
		return unsafe.Pointer(&value), GetType("{className}.%[1]s"), nil`
var mapStrGetValueTemplate = `		if len(parts) < 3 {
			return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil
		}
		key := unsafe.String(unsafe.SliceData(parts[2]), len(parts[2]))
		value, ok := obj.%[1]s[key]
		if !ok {
			return nil, nil, fmt.Errorf("key not found in map %[1]s: %%s", key)
		}
		if len(parts) > 3 {
			return nil, nil, fmt.Errorf("field %%s is not a nested structure", parts[0])
		}
		return unsafe.Pointer(&value), GetType("{className}.%[1]s"), nil`

var defaultGetValueTemplate = `		if len(parts) > 3 {
			return nil, nil, fmt.Errorf("field %%s is not a nested structure", parts[1])
		}
		return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil`

const pathKey = "unsafe.String(unsafe.SliceData(parts[2]), len(parts[2]))"

func parseMapKey(key fieldShape) string {
	switch {
	case key.scalar == reflect.Bool:
		return "strconv.ParseBool(" + pathKey + ")"
	case key.isUnsignedScalar():
		return fmt.Sprintf("strconv.ParseUint(%s, 10, %d)", pathKey, key.integerBits())
	}
	return fmt.Sprintf("strconv.ParseInt(%s, 10, %d)", pathKey, key.integerBits())
}

var mapParsedKeyGetValueTemplate = `		if len(parts) < 3 {
			return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil
		}
		parsedKey, err := %[3]s
		if err != nil {
			return nil, nil, fmt.Errorf("invalid key for map %[1]s: %%s", parts[2])
		}
		key := %[2]s(parsedKey)
		value, ok := obj.%[1]s[key]
		if !ok {
			return nil, nil, fmt.Errorf("key not found in map %[1]s: %%v", key)
		}
		if len(parts) > 3 {
			return nil, nil, fmt.Errorf("field %%s is not a nested structure", parts[1])
		}
		return unsafe.Pointer(&value), GetType("{className}.%[1]s"), nil`
var mapParsedKeyStructGetValueTemplate = `		if len(parts) < 3 {
			return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil
		}
		parsedKey, err := %[3]s
		if err != nil {
			return nil, nil, fmt.Errorf("invalid key for map %[1]s: %%s", parts[2])
		}
		key := %[2]s(parsedKey)
		value, ok := obj.%[1]s[key]
		if !ok {
			return nil, nil, fmt.Errorf("key not found in map %[1]s: %%v", key)
		}
		if value == nil {
			return nil, nil, errNotSet
		}
		if len(parts) > 3 {
			return value.getValueUnsafePointer(parts[2:])
		}
		return unsafe.Pointer(&value), GetType("{className}.%[1]s"), nil`

// marshalJsonTemplate emits the three ways to serialise a message.
//
// MarshalJSON is fixed by encoding/json.Marshaler — no parameters, all fields — so it
// is what json.Marshal and anything embedding this message will call. The masked
// variant therefore needs a different name, and differing from MarshalJSON only by
// the case of "JSON" made the two far too easy to confuse; hence MarshalJSONWithMask.
var marshalJsonTemplate = `
// MarshalJSONWithMask serialises dst, emitting only the fields mask admits. Pass
// FieldsMasksZero to emit everything; a nil FieldsMask panics.
func (dst *{className}) MarshalJSONWithMask(mask FieldsMask) ([]byte, error) {
	var bb  bytes.Buffer
	write{qtcName}(&bb, dst, mask)
	return bb.Bytes(), nil
}

// WriteJSONTo serialises dst straight into w, without the intermediate buffer
// MarshalJSONWithMask allocates.
func (dst *{className}) WriteJSONTo(w io.Writer, mask FieldsMask)  {
	write{qtcName}(w, dst, mask)
}

// MarshalJSON implements encoding/json.Marshaler, emitting every field. It is what
// json.Marshal calls, so it cannot take a mask; use MarshalJSONWithMask for that.
func (dst *{className}) MarshalJSON() ([]byte, error) {
	var bb  bytes.Buffer
	write{qtcName}(&bb, dst, FieldsMasksZero)
	return bb.Bytes(), nil
}
`

var filterTemplate = `
func (obj *{className}) filter(modifier FieldModifier, path []byte) {
{filterFunction}
}

func (obj *{className}) Filter(modifier FieldModifier) {
	initPath := getSliceByte()
	defer putSliceByte(initPath)
	obj.filter(modifier, append(initPath, []byte("{className}")...))
}
`

var filterSimpleTemplate = "\t// %[1]s - simple field\n"

var filterStructpbTemplate = `	if obj.%[1]s != nil {
		filterStructpbStruct(obj.%[1]s, modifier, append(path, []byte(".%[1]s")...))
	}
`

var filterPtrStructTemplate = `	if obj.%[1]s != nil {
		obj.%[1]s.filter(modifier, append(path, []byte(".%[1]s")...))
	}
`

var filterSliceStructTemplate = `	for i := range obj.%[1]s {
		if obj.%[1]s[i] != nil {
			obj.%[1]s[i].filter(modifier, append(path, []byte(".%[1]s")...))
		}
	}
`

var filterStructpbCollectionTemplate = `	if len(obj.%[1]s) != 0 {
		fieldPath := append(path, []byte(".%[1]s")...)
		for _, s := range obj.%[1]s {
			filterStructpbStruct(s, modifier, fieldPath)
		}
	}
`

var filterMapStructTemplate = `	for k, v := range obj.%[1]s {
		if v != nil {
			v.filter(modifier, append(path, []byte(".%[1]s")...))
			obj.%[1]s[k] = v
		}
	}
`
