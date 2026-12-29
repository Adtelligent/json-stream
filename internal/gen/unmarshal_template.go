package gen

import (
	"bytes"
	"strings"
)

func (f *srcFile) unmarshalFile() (string, error) {
	var buf bytes.Buffer
	header := strings.Replace(packageTemplate, "{packageName}", f.packageName, -1)
	customCode := customCodeTemplate
	if f.opts.IsBoolAsInt {
		customCode = boolDecoderCodeTemplate + customCodeTemplate
	}
	header = strings.Replace(header, "{customCode}", customCode, -1)
	buf.WriteString(header)

	extensionHead, extensionTail, _ := strings.Cut(customExtensionTemplate, "{updateBody}")
	updateFieldHead, updateFieldTail, _ := strings.Cut(updateFieldTemplate, "{bindingBlocks}")
	buf.WriteString(extensionHead)

	for structName, fi := range f.registry.fieldsInOrder() {
		if fi.shape.kind != shapeOneof {
			continue
		}
		fieldBlock := strings.Replace(updateFieldHead, "{fullStructName}", f.packageName+"."+structName, -1)
		fieldBlock = strings.Replace(fieldBlock, "{fieldName}", fi.name, -1)
		buf.WriteString(fieldBlock)
		for _, variant := range f.registry.oneofOf(fi.shape.typeName).variantsInOrder() {
			if !variant.hasValue {
				continue
			}
			block := strings.Replace(bindingBlockTemplate, "{fieldName}", fi.name, -1)
			block = strings.Replace(block, "{impl}", variant.wrapper, -1)
			block = strings.Replace(block, "{jsonName}", variant.jsonName, -1)
			block = strings.Replace(block, "{decoderName}", variantDecoderName(variant), -1)
			buf.WriteString(block)
		}
		buf.WriteString(updateFieldTail)
	}
	neededByteDecoders := make(map[string]struct{}, len(byteStringDecoders))
	for structName, fi := range f.registry.fieldsInOrder() {
		if !f.rendersBytesAsString(structName, fi) {
			continue
		}
		jsonName := getJsonName(fi)
		if jsonName == "" {
			continue
		}
		decoderName := byteStringDecoderFor(fi)
		neededByteDecoders[decoderName] = struct{}{}
		template := byteStringUpdateFieldTemplate
		if jsonName == jsoniterBindingName(fi) {
			template = byteStringOwnBindingTemplate
		}
		block := strings.Replace(template, "{fullStructName}", f.packageName+"."+structName, -1)
		block = strings.Replace(block, "{goFieldName}", fi.name, -1)
		block = strings.Replace(block, "{jsonName}", jsonName, -1)
		block = strings.Replace(block, "{decoderName}", decoderName, -1)
		buf.WriteString(block)
	}

	buf.WriteString(extensionTail)

	for oneof := range f.registry.oneofsInOrder() {
		_, isStrict := f.strict[oneof.iface]
		for _, variant := range oneof.variantsInOrder() {
			if !variant.hasValue {
				continue
			}
			block := strings.Replace(decoderTemplate, "{decoderName}", variantDecoderName(variant), -1)
			block = strings.Replace(block, "{impl}", variant.wrapper, -1)
			block = strings.Replace(block, "{firstFieldName}", variant.value.name, -1)
			// The interface type name is the unexported type string, e.g. "isBidRequest_DistributionchannelOneof"
			block = strings.Replace(block, "{interfaceType}", oneof.iface, -1)
			check := ""
			if isStrict {
				check = strictCheck(oneof, variant)
			}
			buf.WriteString(strings.Replace(block, "{strictCheck}", check, 1))
		}
	}

	createDecoder := createDecoderNoop
	if f.opts.IsBoolAsInt {
		createDecoder = createDecoderBool
	}
	buf.WriteString(strings.Replace(extensionMethodsTemplate, "{createDecoder}", createDecoder, 1))
	buf.WriteString(extensionMethodsTemplateTail)

	if f.opts.IsBoolAsInt {
		buf.WriteString(boolDecoderMethodTemplate)
	}
	for _, decoder := range byteStringDecoders {
		if _, isNeeded := neededByteDecoders[decoder.name]; isNeeded {
			buf.WriteString(decoder.declaration)
		}
	}
	if len(neededByteDecoders) > 0 {
		buf.WriteString(readStringBytesTemplate)
	}

	return writeImports(buf.Bytes(), unmarshalImports)
}

func variantDecoderName(variant oneofVariant) string {
	return "myInterfaceFieldDecoder" + variant.wrapper + "_"
}

var unmarshalImports = []goImport{
	{"fmt", "\t\"fmt\""},
	{"unsafe", "\t\"unsafe\""},
	{"reflect", "\t\"reflect\""},
	{"jsoniter", "\tjsoniter \"github.com/json-iterator/go\""},
	{"reflect2", "\t\"github.com/modern-go/reflect2\""},
}

var byteStringDecoders = []struct {
	name        string
	declaration string
}{
	{byteStringDecoderName, byteStringDecoderTypeTemplate},
	{bytePtrStringDecoderName, bytePtrStringDecoderTypeTemplate},
}

const (
	byteStringDecoderName    = "byteStringDecoder"
	bytePtrStringDecoderName = "bytePtrStringDecoder"
)

func byteStringDecoderFor(fi fieldInfo) string {
	if fi.shape.kind == shapePointer {
		return bytePtrStringDecoderName
	}
	return byteStringDecoderName
}

func jsoniterBindingName(fi fieldInfo) string {
	name, _, _ := strings.Cut(fi.tag.Get("json"), ",")
	if name == "" {
		return fi.name
	}
	return name
}

var packageTemplate = `package {packageName}

import (
)

// jsonAPI is this package's own frozen jsoniter config. It must not be
// jsoniter.ConfigCompatibleWithStandardLibrary: that is a process-wide singleton, so
// registering our extension on it would change JSON decoding for every other
// package in the binary that uses the same config.
var jsonAPI = jsoniter.Config{
	EscapeHTML:             true,
	SortMapKeys:            true,
	ValidateJsonRawMessage: true,
}.Froze()

{customCode}
`
var customCodeTemplate = `func init() {
	jsonAPI.RegisterExtension(&customExtension{})
}

func UnmarshalJson(data []byte, v interface{}) error {
	return jsonAPI.Unmarshal(data, v)
}
`

var boolDecoderCodeTemplate = `type customBoolDecoder struct{}
`
var extensionMethodsTemplate = `func (ext *customExtension) CreateMapKeyDecoder(typ reflect2.Type) jsoniter.ValDecoder { return nil }
func (ext *customExtension) CreateMapKeyEncoder(typ reflect2.Type) jsoniter.ValEncoder { return nil }
{createDecoder}
func (ext *customExtension) CreateEncoder(typ reflect2.Type) jsoniter.ValEncoder { return nil }`

// createDecoderNoop is used when -boolToInt is off and nothing needs a custom decoder.
var createDecoderNoop = `func (ext *customExtension) CreateDecoder(typ reflect2.Type) jsoniter.ValDecoder { return nil }`

// createDecoderBool registers the numeric-bool decoder on this package's own config.
// It used to be jsoniter.RegisterTypeDecoder("bool", ...), which writes to a
// process-wide registry and therefore changed how every other package in the binary
// decoded booleans.
var createDecoderBool = `func (ext *customExtension) CreateDecoder(typ reflect2.Type) jsoniter.ValDecoder {
	if typ.Kind() == reflect.Bool {
		return &customBoolDecoder{}
	}
	return nil
}`

var extensionMethodsTemplateTail = `
func (ext *customExtension) DecorateDecoder(typ reflect2.Type, decoder jsoniter.ValDecoder) jsoniter.ValDecoder {
	return decoder
}
func (ext *customExtension) DecorateEncoder(typ reflect2.Type, encoder jsoniter.ValEncoder) jsoniter.ValEncoder {
	return encoder
}
`

var boolDecoderMethodTemplate = `
func (d *customBoolDecoder) Decode(ptr unsafe.Pointer, iter *jsoniter.Iterator) {
	switch iter.WhatIsNext() {
	case jsoniter.NumberValue:
		num := iter.ReadInt64()
		var b bool
		switch num {
		case 0:
			b = false
		case 1:
			b = true
		default:
			iter.ReportError("customBoolDecoder", fmt.Sprintf("invalid numeric value: %d", num))
			return
		}
		*(*bool)(ptr) = b
	case jsoniter.BoolValue:
		*(*bool)(ptr) = iter.ReadBool()
	default:
		iter.ReportError("customBoolDecoder", "unexpected type for bool")
	}
}
`
var decoderTemplate = `type {decoderName} struct {
	defaultDecoder jsoniter.ValDecoder
	fieldName string
}

func (d {decoderName}) GetFieldName() string { return d.fieldName }

// Decode reads the member into the oneof. A null is a member the message does not have:
// it takes back this member if the oneof holds it, as a null does for any other field,
// and leaves another member alone, so that "app":null does not cost a request its site.
func (d {decoderName}) Decode(ptr unsafe.Pointer, iter *jsoniter.Iterator) {
	oneof := (*{interfaceType})(ptr)
	if iter.ReadNil() {
		if _, ok := (*oneof).(*{impl}); ok {
			*oneof = nil
		}
		return
	}
{strictCheck}	instance := new({impl})
	iter.ReadVal(&instance.{firstFieldName})
	*oneof = instance
}
`
var customExtensionTemplate = `type customExtension struct{}

func (ext *customExtension) UpdateStructDescriptor(structDescriptor *jsoniter.StructDescriptor) {
{updateBody}
}
`
var bindingBlockTemplate = `				binding_{fieldName}_{impl} := &jsoniter.Binding{
					Field: field.Field,
					FromNames: []string{"{jsonName}"},
					ToNames: []string{"{jsonName}"},
					Encoder: field.Encoder,
					Decoder: {decoderName}{defaultDecoder: field.Decoder, fieldName: "{jsonName}"},
				}
				{
					rv := reflect.ValueOf(binding_{fieldName}_{impl}).Elem()
					lf := rv.FieldByName("levels")
					reflect.NewAt(lf.Type(), unsafe.Pointer(lf.UnsafeAddr())).Elem().Set(reflect.ValueOf([]int{baseLevel}))
				}
				structDescriptor.Fields = append(structDescriptor.Fields, binding_{fieldName}_{impl})
				baseLevel++
`
var updateFieldTemplate = `	if structDescriptor.Type.String() == "{fullStructName}" {
		for _, field := range structDescriptor.Fields {
			if field.Field.Name() == "{fieldName}" {
				baseLevel := len(structDescriptor.Fields) + 1
{bindingBlocks}
			}
		}
	}
`

var byteStringOwnBindingTemplate = `	if structDescriptor.Type.String() == "{fullStructName}" {
		for _, field := range structDescriptor.Fields {
			if field.Field.Name() == "{goFieldName}" {
				field.Decoder = &{decoderName}{}
				break
			}
		}
	}
`

var byteStringUpdateFieldTemplate = `	if structDescriptor.Type.String() == "{fullStructName}" {
		for _, field := range structDescriptor.Fields {
			if field.Field.Name() == "{goFieldName}" {
				baseLevel := len(structDescriptor.Fields) + 1
				byteBinding := &jsoniter.Binding{
					Field:     field.Field,
					FromNames: []string{"{jsonName}"},
					ToNames:   []string{"{jsonName}"},
					Encoder:   field.Encoder,
					Decoder:   &{decoderName}{},
				}
				{
					rv := reflect.ValueOf(byteBinding).Elem()
					lf := rv.FieldByName("levels")
					reflect.NewAt(lf.Type(), unsafe.Pointer(lf.UnsafeAddr())).Elem().Set(reflect.ValueOf([]int{baseLevel}))
				}
				structDescriptor.Fields = append(structDescriptor.Fields, byteBinding)
				break
			}
		}
	}
`

var byteStringDecoderTypeTemplate = `type byteStringDecoder struct{}

func (d *byteStringDecoder) Decode(ptr unsafe.Pointer, iter *jsoniter.Iterator) {
	switch iter.WhatIsNext() {
	case jsoniter.NilValue:
		iter.ReadNil()
		*((*[]byte)(ptr)) = nil
	case jsoniter.StringValue:
		*((*[]byte)(ptr)) = readStringBytes(iter)
	default:
		iter.ReportError("byteStringDecoder", "expected string or null")
	}
}
`

var bytePtrStringDecoderTypeTemplate = `type bytePtrStringDecoder struct{}

func (d *bytePtrStringDecoder) Decode(ptr unsafe.Pointer, iter *jsoniter.Iterator) {
	switch iter.WhatIsNext() {
	case jsoniter.NilValue:
		iter.ReadNil()
		*((**[]byte)(ptr)) = nil
	case jsoniter.StringValue:
		dst := new([]byte)
		*dst = readStringBytes(iter)
		*((**[]byte)(ptr)) = dst
	default:
		iter.ReportError("bytePtrStringDecoder", "expected string or null")
	}
}
`

var readStringBytesTemplate = `
func readStringBytes(iter *jsoniter.Iterator) []byte {
	s := iter.ReadString()
	if len(s) < 2 {
		return []byte(s)
	}
	return unsafe.Slice(unsafe.StringData(s), len(s))
}
`
