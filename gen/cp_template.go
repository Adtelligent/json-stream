package gen

import (
	"bytes"
	"fmt"
	"reflect"
	"regexp"
	"strings"
)

var regexpForPackage = regexp.MustCompile(`\b\w+\.`)

func (f *SrcFile) getCopyFromImplementation(structureName string, si *StructInfo) ([]byte, error) {
	var result bytes.Buffer
	var template string
	isImplementator := f.isImplementator(structureName)

	for _, field := range si.Fields {
		switch field.Kind {
		case reflect.Chan, reflect.Func, reflect.UnsafePointer:
			continue
		case reflect.Array:
			template = fmt.Sprintf(`
				for i := range src.%[1]s {
					dst.%[1]s[i] = src.%[1]s[i]
				}
			`, field.Name)
		case reflect.Struct:
			template = fmt.Sprintf("\tdst.%[1]s = src.%[1]s.copy(redefiner, append(wildcardPath, []byte(\".%[1]s\")...))\n", field.Name)
		case reflect.Map:
			className := regexpForPackage.ReplaceAllString(field.TypeStr, "")
			if isMapElemPtrToStruct(field.MapElem) || isStructTypeWithRegistry(field.MapElem, f.Registry.NamedTypes) {
				keyKind := deriveKindFromName(field.MapKey)
				switch keyKind {
				case reflect.String:
					template = fmt.Sprintf(mapStrCopyTemplateForPointer, field.Name, className)
				case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
					reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
					template = fmt.Sprintf(mapIntCopyTemplateForPointer, field.Name, className)
				default:
					return nil, fmt.Errorf("unsupported map key type for field %s", field.Name)
				}
			} else {
				template = fmt.Sprintf(mapCopyTemplate, field.Name, className)
			}
		case reflect.Slice:
			if field.IsPtr {
				template = fmt.Sprintf(sliceOfPointerCopyTemplate, field.Name, field.ElemType)
			} else {
				template = fmt.Sprintf("\tdst.%[1]s = append(dst.%[1]s[:0], src.%[1]s...)\n", field.Name)
			}
		case reflect.Ptr:
			elemTypeStr := strings.TrimPrefix(field.TypeStr, "*")
			if elemTypeStr == "structpb.Struct" || elemTypeStr == "structpb.Value" {
				template = fmt.Sprintf(structpbCopyTemplate, field.Name, elemTypeStr)
			} else if isStructTypeWithRegistry(elemTypeStr, f.Registry.NamedTypes) {
				fieldType := strings.Replace(field.ElemType, f.PackageName+".", "", 1)
				if isImplementator {
					template = fmt.Sprintf(pointerCopyTemplateImplementatorWithNilCheck, field.Name, fieldType)
				} else {
					template = fmt.Sprintf(pointerCopyTemplate, field.Name, fieldType)
				}
			} else {
				template = fmt.Sprintf("\tdst.%s = src.%s\n", field.Name, field.Name)
			}
		case reflect.Interface:
			var interfaceCodeBuffer bytes.Buffer
			for i, v := range f.findInterfaceImplementatorsByName(field.TypeStr) {
				wrapperSI := f.Registry.Structs[v]
				if wrapperSI != nil && len(wrapperSI.Fields) > 0 {
					innerField := wrapperSI.Fields[0]
					nilCheck := ""
					if innerField.IsPtr || innerField.Kind == reflect.Interface {
						nilCheck = fmt.Sprintf(" && v%d.%s != nil", i, innerField.Name)
					}

					// The redefiner is handed a destination of the same type as the
					// source — the wrapper's inner field, not the oneof interface —
					// so writing to it is type-safe. The new wrapper is only attached
					// when the redefiner says it wrote something; on RedefineDrop the
					// oneof is left empty.
					interfaceCodeBuffer.WriteString(fmt.Sprintf(`if v%[1]d, ok := src.%[2]s.(*%[3]s); ok%[6]s {
			w%[1]d := &%[3]s{}
			switch redefiner.Redefine("%[5]s.%[4]s", wildcardPath, []byte("%[4]s"), unsafe.Pointer(&v%[1]d.%[4]s), unsafe.Pointer(&w%[1]d.%[4]s)) {
			case RedefineKeep:
				dst.%[2]s = v%[1]d.copy(redefiner, append(wildcardPath, []byte(".%[4]s")...))
			case RedefineSet:
				dst.%[2]s = w%[1]d
			}
		} else `, i, field.Name, v, innerField.Name, structureName, nilCheck))
				} else {
					interfaceCodeBuffer.WriteString(fmt.Sprintf(`if v%[1]d, ok := src.%[2]s.(*%[3]s); ok {
			dst.%[2]s = v%[1]d.copy(redefiner, wildcardPath)
		} else `, i, field.Name, v))
				}
			}
			interfaceCodeBuffer.WriteString(fmt.Sprintf(`{
			log.Printf("unknown %[1]s %%v", dst.%[1]s)
		}`, field.Name))

			template = fmt.Sprintf(interfaceCopyTemplate, field.Name, interfaceCodeBuffer.Bytes())
			result.WriteString(template)
			continue
		default:
			template = fmt.Sprintf("\tdst.%s = src.%s\n", field.Name, field.Name)
		}

		if isImplementator {
			result.WriteString(template)
		} else {
			result.WriteString(wrapCpTemplateWithRedefiner(structureName, template, field.Name))
		}
	}
	return result.Bytes(), nil
}

func wrapCpTemplateWithRedefiner(className string, template string, fieldName string) string {
	indentedTemplate := indentLines(template, "\t")
	// RedefineSet and RedefineDrop both mean "do not copy": dst starts out zeroed, and
	// a redefiner that returned RedefineSet has already written its replacement.
	return fmt.Sprintf("\tif redefiner.Redefine(\"%[2]s.%[1]s\", wildcardPath, []byte(\"%[1]s\"), unsafe.Pointer(&src.%[1]s), unsafe.Pointer(&dst.%[1]s)) == RedefineKeep {\n%[3]s\t}\n", fieldName, className, indentedTemplate)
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

func generateCopyFunction(className, copyFunction string) string {
	result := strings.ReplaceAll(copyFromTemplate, "{className}", className)
	result = strings.ReplaceAll(result, "{copyFunction}", copyFunction)
	result = strings.ReplaceAll(result, "{copyFromBody}", buildCopyFromBody(className, copyFunction, false))
	return result
}

func generateCopyFunctionForImplementator(className, copyFunction string) string {
	result := strings.ReplaceAll(copyFromTemplate, "{className}", className)
	result = strings.ReplaceAll(result, "{copyFunction}", copyFunction)
	result = strings.ReplaceAll(result, "{copyFromBody}", buildCopyFromBody(className, copyFunction, true))
	return result
}

func buildCopyFromBody(className, copyFunction string, isImplementator bool) string {
	if strings.TrimSpace(copyFunction) == "" && !isImplementator {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("\tinitPath := getSliceByte()\n")
	sb.WriteString("\tdefer func() {\n\t\tputSliceByte(initPath)\n\t}()\n")
	sb.WriteString(fmt.Sprintf("\twildcardPath := append(initPath, []byte(\"%s\")...)\n", className))
	sb.WriteString("\tredefiner := DefaultFieldsRedefiner\n")
	if isImplementator {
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

func (f *SrcFile) getFilterImplementation(structureName string, si *StructInfo) ([]byte, error) {
	var result bytes.Buffer
	var template string
	isImplementator := f.isImplementator(structureName)

	for _, field := range si.Fields {
		switch field.Kind {
		case reflect.Chan, reflect.Func, reflect.UnsafePointer:
			continue
		case reflect.Struct:
			template = fmt.Sprintf("\tobj.%[1]s.filter(modifier, append(path, []byte(\".%[1]s\")...))\n", field.Name)
		case reflect.Ptr:
			elemTypeStr := strings.TrimPrefix(field.TypeStr, "*")
			if field.TypeStr == "*structpb.Struct" {
				template = fmt.Sprintf(filterStructpbTemplate, field.Name)
			} else if field.TypeStr == "*structpb.Value" {
				template = fmt.Sprintf(filterSimpleTemplate, field.Name)
			} else if isStructTypeWithRegistry(elemTypeStr, f.Registry.NamedTypes) {
				template = fmt.Sprintf(filterPtrStructTemplate, field.Name)
			} else {
				template = fmt.Sprintf(filterSimpleTemplate, field.Name)
			}
		case reflect.Slice:
			if field.IsPtr {
				// slice of pointer to struct
				template = fmt.Sprintf(filterSliceStructTemplate, field.Name)
			} else if isStructTypeWithRegistry(field.ElemType, f.Registry.NamedTypes) {
				template = fmt.Sprintf(filterSliceStructTemplate, field.Name)
			} else {
				template = fmt.Sprintf(filterSimpleTemplate, field.Name)
			}
		case reflect.Map:
			if isMapElemPtrToStruct(field.MapElem) || isStructTypeWithRegistry(field.MapElem, f.Registry.NamedTypes) {
				template = fmt.Sprintf(filterMapStructTemplate, field.Name)
			} else {
				template = fmt.Sprintf(filterSimpleTemplate, field.Name)
			}
		case reflect.Interface:
			template = fmt.Sprintf(filterSimpleTemplate, field.Name)
		default:
			template = fmt.Sprintf(filterSimpleTemplate, field.Name)
		}

		if isImplementator {
			result.WriteString(template)
		} else {
			result.WriteString(wrapFilterTemplateWithModifier(structureName, template, field.Name))
		}
	}
	return result.Bytes(), nil
}

func wrapFilterTemplateWithModifier(className string, template string, fieldName string) string {
	indentedTemplate := indentLines(template, "\t")
	return fmt.Sprintf(`	if modifier.Keep(path, []byte("%[1]s")) {
%[2]s	} else {
		ZeroValue(unsafe.Pointer(&obj.%[1]s), GetType("%[3]s.%[1]s"))
	}
`, fieldName, indentedTemplate, className)
}

func generateFilterFunction(className, filterFunction string) string {
	result := strings.ReplaceAll(filterTemplate, "{className}", className)
	result = strings.ReplaceAll(result, "{filterFunction}", filterFunction)
	return result
}

func generateFilterFunctionForImplementator(className, filterFunction string) string {
	suppressUnused := "\t_ = modifier\n\t_ = path\n"
	result := strings.ReplaceAll(filterTemplate, "{className}", className)
	result = strings.ReplaceAll(result, "{filterFunction}", suppressUnused+filterFunction)
	return result
}

func generateGetValueUnsafePointerMethod(className string, si *StructInfo, namedTypes map[string]reflect.Kind) string {
	var caseEntries []string
	for _, field := range si.Fields {
		var caseCode string
		fieldCaseHeader := fmt.Sprintf("\tif bytes.Equal(parts[1],[]byte(\"%s\")) {\n", field.Name)
		switch field.Kind {
		case reflect.Chan, reflect.Func, reflect.UnsafePointer, reflect.Interface:
			continue
		case reflect.Struct:
			caseCode = fmt.Sprintf(structGetValueTemplate, field.Name)
		case reflect.Ptr:
			elemTypeStr := strings.TrimPrefix(field.TypeStr, "*")
			if isStructTypeWithRegistry(elemTypeStr, namedTypes) && field.TypeStr != "*structpb.Struct" && field.TypeStr != "*structpb.Value" {
				caseCode = fmt.Sprintf(ptrStructGetValueTemplate, field.Name)
			} else {
				caseCode = fmt.Sprintf(ptrGetValueTemplate, field.Name)
			}
		case reflect.Slice:
			if field.IsPtr {
				// slice of pointer to struct
				caseCode = fmt.Sprintf(sliceStructGetValueTemplate, field.Name)
			} else {
				caseCode = fmt.Sprintf(sliceGetValueTemplate, field.Name)
			}
		case reflect.Map:
			keyKind := deriveKindFromName(field.MapKey)
			switch keyKind {
			case reflect.String:
				if isMapElemPtrToStruct(field.MapElem) {
					caseCode = fmt.Sprintf(mapStrStructGetValueTemplate, field.Name)
				} else {
					caseCode = fmt.Sprintf(mapStrGetValueTemplate, field.Name)
				}
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				if isMapElemPtrToStruct(field.MapElem) {
					caseCode = fmt.Sprintf(mapIntStructGetValueTemplate, field.Name, field.MapKey)
				} else {
					caseCode = fmt.Sprintf(mapIntGetValueTemplate, field.Name, field.MapKey)
				}
			case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
				if isMapElemPtrToStruct(field.MapElem) {
					caseCode = fmt.Sprintf(mapUintStructGetValueTemplate, field.Name, field.MapKey)
				} else {
					caseCode = fmt.Sprintf(mapUintGetValueTemplate, field.Name, field.MapKey)
				}
			default:
				caseCode = fmt.Sprintf(`	return nil, nil, fmt.Errorf("unsupported map key type for field %[1]s", "%[1]s")
`, field.Name)
			}
		default:
			caseCode = fmt.Sprintf(defaultGetValueTemplate, field.Name)
		}
		caseEntry := fieldCaseHeader + caseCode + "\n\t}\n"
		caseEntries = append(caseEntries, caseEntry)
	}
	mapCases := strings.Join(caseEntries, "\n")
	methodCode := strings.ReplaceAll(getUnsafePointerTemplate, "{cases}", mapCases)
	methodCode = strings.ReplaceAll(methodCode, "{className}", className)
	return methodCode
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
var mapStrCopyTemplateForPointer = `	if len(src.%[1]s) == 0 {
		if len(dst.%[1]s) != 0 {
			dst.%[1]s = make(%[2]s, len(dst.%[1]s))
		}
	} else {
		dst.%[1]s = make(%[2]s, len(src.%[1]s))
		for k, v := range src.%[1]s {
			if v == nil {
				dst.%[1]s[k] = nil
			} else {
				dst.%[1]s[k] = v.copy(redefiner, append(wildcardPath, []byte(".%[1]s")...))
			}
		}
	}
`

var mapIntCopyTemplateForPointer = `	if len(src.%[1]s) == 0 {
		if len(dst.%[1]s) != 0 {
			dst.%[1]s = make(%[2]s, len(dst.%[1]s))
		}
	} else {
		dst.%[1]s = make(%[2]s, len(src.%[1]s))
		for k, v := range src.%[1]s {
			if v == nil {
				dst.%[1]s[k] = nil
			} else {
				dst.%[1]s[k] = v.copy(redefiner, append(wildcardPath, []byte(".%[1]s")...))
			}
		}
	}
`

var sliceOfPointerCopyTemplate = `	if shareSubtree(redefiner, wildcardPath, []byte("%[1]s")) {
		dst.%[1]s = src.%[1]s
	} else {
		dst.%[1]s = dst.%[1]s[:0]
		for _, d := range src.%[1]s {
			if d == nil {
				dst.%[1]s = append(dst.%[1]s, nil)
			} else {
				dst.%[1]s = append(dst.%[1]s, d.copy(redefiner, append(wildcardPath, []byte(".%[1]s")...)))
			}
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
var pointerCopyTemplateImplementatorWithNilCheck = `	if src.%[1]s != nil {
		dst.%[1]s = src.%[1]s.copy(redefiner, wildcardPath)
	}
`
var interfaceCopyTemplate = `
	if src.%[1]s != nil {
		%[2]s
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
	parts := bytes.Split(pathToField, []byte("."))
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
			return nil, nil, fmt.Errorf("field %[1]s is nil")
		}
		if len(parts) > 2 {
			return obj.%[1]s.getValueUnsafePointer(parts[1:])
		}
		return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil`
var ptrGetValueTemplate = `		if len(parts) > 2 {
			return nil, nil, fmt.Errorf("field %%s is not a nested structure", parts[0])
		}
		if obj.%[1]s == nil {
			return nil, nil, fmt.Errorf("field %[1]s is nil")
		}
		return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil`
var sliceStructGetValueTemplate = `		if len(parts) < 3 {
			return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil
		}
		index, err := strconv.Atoi(unsafe.String(unsafe.SliceData(parts[2]), len(parts[2])))
		if err != nil {
			if len(obj.%[1]s) == 0 {
				return nil, nil, fmt.Errorf("slice %[1]s is empty")
			}
			if obj.%[1]s[0] == nil {
				return nil, nil, fmt.Errorf("nil element at index 0 in slice %[1]s")
			}
			return obj.%[1]s[0].getValueUnsafePointer(parts[1:])
		}
		if index < 0 || index >= len(obj.%[1]s) {
			return nil, nil, fmt.Errorf("invalid index for slice %[1]s: %%d", index)
		}
		if obj.%[1]s[index] == nil {
			return nil, nil, fmt.Errorf("nil element at index %%d in slice %[1]s", index)
		}
		if len(parts) > 3 {
			return obj.%[1]s[index].getValueUnsafePointer(parts[2:])
		}
		return unsafe.Pointer(&obj.%[1]s[index]), GetType("{className}.%[1]s"), nil`
var sliceGetValueTemplate = `		if len(parts) < 3 {
			return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil
		}
		index, err := strconv.Atoi(unsafe.String(unsafe.SliceData(parts[2]), len(parts[2])))
		if err != nil {
			if len(obj.%[1]s) == 0 {
				return nil, nil, fmt.Errorf("slice %[1]s is empty")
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
			return nil, nil, fmt.Errorf("nil value for key %%s in map %[1]s", key)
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

var mapIntStructGetValueTemplate = `		if len(parts) < 3 {
			return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil
		}
		keyInt, err := strconv.Atoi(unsafe.String(unsafe.SliceData(parts[2]), len(parts[2])))
		if err != nil {
			return nil, nil, fmt.Errorf("invalid key for map %[1]s: %%s", parts[2])
		}
		key := %[2]s(keyInt)
		value, ok := obj.%[1]s[key]
		if !ok {
			return nil, nil, fmt.Errorf("key not found in map %[1]s: %%d", key)
		}
		if value == nil {
			return nil, nil, fmt.Errorf("nil value for key %%v in map %[1]s", key)
		}
		if len(parts) > 3 {
			return value.getValueUnsafePointer(parts[2:])
		}
		return unsafe.Pointer(&value), GetType("{className}.%[1]s"), nil`
var defaultGetValueTemplate = `		if len(parts) > 3 {
			return nil, nil, fmt.Errorf("field %%s is not a nested structure", parts[1])
		}
		return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil`
var mapUintGetValueTemplate = `		if len(parts) < 3 {
			return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil
		}
		keyUint, err := strconv.ParseUint(parts[2], 10, 64)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid key for map %[1]s: %%s", parts[1])
		}
		key := %[2]s(keyUint)
		value, ok := obj.%[1]s[key]
		if !ok {
			return nil, nil, fmt.Errorf("key not found in map %[1]s: %%d", key)
		}
		if len(parts) > 3 {
			return nil, nil, fmt.Errorf("field %%s is not a nested structure", parts[0])
		}
		return unsafe.Pointer(&value), GetType("{className}.%[1]s"), nil`
var mapUintStructGetValueTemplate = `		if len(parts) < 3 {
			return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil
		}
		keyUint, err := strconv.ParseUint(parts[2], 10, 64)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid key for map %[1]s: %%s", parts[1])
		}
		key := %[2]s(keyUint)
		value, ok := obj.%[1]s[key]
		if !ok {
			return nil, nil, fmt.Errorf("key not found in map %[1]s: %%d", key)
		}
		if value == nil {
			return nil, nil, fmt.Errorf("nil value for key %%v in map %[1]s", key)
		}
		if len(parts) > 3 {
			return value.getValueUnsafePointer(parts[2:])
		}
		return unsafe.Pointer(&value), GetType("{className}.%[1]s"), nil`
var mapIntGetValueTemplate = `		if len(parts) < 3 {
			return unsafe.Pointer(&obj.%[1]s), GetType("{className}.%[1]s"), nil
		}
		keyInt, err := strconv.Atoi(unsafe.String(unsafe.SliceData(parts[2]), len(parts[2])))
		if err != nil {
			return nil, nil, fmt.Errorf("invalid key for map %[1]s: %%s", parts[2])
		}
		key := %[2]s(keyInt)
		value, ok := obj.%[1]s[key]
		if !ok {
			return nil, nil, fmt.Errorf("key not found in map %[1]s: %%d", key)
		}
		if len(parts) > 3 {
			return nil, nil, fmt.Errorf("field %%s is not a nested structure", parts[1])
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

var filterMapStructTemplate = `	for k, v := range obj.%[1]s {
		if v != nil {
			v.filter(modifier, append(path, []byte(".%[1]s")...))
			obj.%[1]s[k] = v
		}
	}
`
