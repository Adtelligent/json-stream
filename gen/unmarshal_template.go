package gen

import (
	"bytes"
	"reflect"
	"strings"
)

func (f *SrcFile) getUnmarshalFile() (string, error) {
	var buf bytes.Buffer
	header := strings.Replace(packageTemplate, "{packageName}", f.PackageName, -1)
	customCode := customCodeTemplate
	fmtImport := ""
	if *boolToInt {
		customCode = boolDecoderCodeTemplate + customCodeTemplate
		fmtImport = "\t\"fmt\""
	}
	header = strings.Replace(header, "{customCode}", customCode, -1)
	header = strings.Replace(header, "{fmtImport}", fmtImport, -1)
	buf.WriteString(header)
	updateBody := ""
	for _, structName := range f.Structures {
		si := f.Registry.Structs[structName]
		if si == nil {
			continue
		}
		for _, fi := range si.Fields {
			if fi.Kind != reflect.Interface {
				continue
			}
			bindingBlocks := ""
			implementators := f.findInterfaceImplementatorsByName(fi.TypeStr)
			for _, impl := range implementators {
				implSI := f.Registry.Structs[impl]
				if implSI == nil || len(implSI.Fields) == 0 {
					continue
				}
				implFirstField := implSI.Fields[0]
				jsonName := getJsonName(implFirstField)
				decoderName := "myInterfaceFieldDecoder" + impl + "_"
				block := strings.Replace(bindingBlockTemplate, "{fieldName}", fi.Name, -1)
				block = strings.Replace(block, "{impl}", impl, -1)
				block = strings.Replace(block, "{jsonName}", jsonName, -1)
				block = strings.Replace(block, "{decoderName}", decoderName, -1)
				bindingBlocks += block
			}
			fieldBlock := strings.Replace(updateFieldTemplate, "{fullStructName}", f.PackageName+"."+structName, -1)
			fieldBlock = strings.Replace(fieldBlock, "{fieldName}", fi.Name, -1)
			fieldBlock = strings.Replace(fieldBlock, "{bindingBlocks}", bindingBlocks, -1)
			updateBody += fieldBlock
		}
	}
	byteDecoderNeeded := false
	for _, structName := range f.Structures {
		si := f.Registry.Structs[structName]
		if si == nil {
			continue
		}
		for _, fi := range si.Fields {
			if !isBytesStringField(structName, fi) {
				continue
			}
			jsonName := getJsonName(fi)
			if jsonName == "" {
				continue
			}
			byteDecoderNeeded = true
			block := strings.Replace(byteStringUpdateFieldTemplate, "{fullStructName}", f.PackageName+"."+structName, -1)
			block = strings.Replace(block, "{goFieldName}", fi.Name, -1)
			block = strings.Replace(block, "{jsonName}", jsonName, -1)
			updateBody += block
		}
	}

	customExtensionSection := strings.Replace(customExtensionTemplate, "{updateBody}", updateBody, -1)
	buf.WriteString(customExtensionSection)

	for _, structName := range f.Structures {
		si := f.Registry.Structs[structName]
		if si == nil {
			continue
		}
		for _, fi := range si.Fields {
			if fi.Kind != reflect.Interface {
				continue
			}
			implementators := f.findInterfaceImplementatorsByName(fi.TypeStr)
			for _, impl := range implementators {
				implSI := f.Registry.Structs[impl]
				if implSI == nil || len(implSI.Fields) == 0 {
					continue
				}
				implFirstField := implSI.Fields[0]
				decoderName := "myInterfaceFieldDecoder" + impl + "_"
				block := strings.Replace(decoderTemplate, "{decoderName}", decoderName, -1)
				block = strings.Replace(block, "{impl}", impl, -1)
				block = strings.Replace(block, "{firstFieldName}", implFirstField.Name, -1)
				// The interface type name is the unexported type string, e.g. "isBidRequest_DistributionchannelOneof"
				block = strings.Replace(block, "{interfaceType}", fi.TypeStr, -1)
				buf.WriteString(block)
			}
		}
	}

	createDecoder := createDecoderNoop
	if *boolToInt {
		createDecoder = createDecoderBool
	}
	buf.WriteString(strings.Replace(extensionMethodsTemplate, "{createDecoder}", createDecoder, 1))
	buf.WriteString(extensionMethodsTemplateTail)

	if *boolToInt {
		buf.WriteString(boolDecoderMethodTemplate)
	}
	if byteDecoderNeeded {
		buf.WriteString(byteStringDecoderTypeTemplate)
	}

	return buf.String(), nil
}

var packageTemplate = `package {packageName}

import (
{fmtImport}
	"unsafe"
	"reflect"
	jsoniter "github.com/json-iterator/go"
	"github.com/modern-go/reflect2"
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

func (d {decoderName}) Decode(ptr unsafe.Pointer, iter *jsoniter.Iterator) {
	instance := new({impl})
	iter.ReadVal(&instance.{firstFieldName})
	*((*{interfaceType})(ptr)) = instance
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

var byteStringUpdateFieldTemplate = `	if structDescriptor.Type.String() == "{fullStructName}" {
		for _, field := range structDescriptor.Fields {
			if field.Field.Name() == "{goFieldName}" {
				baseLevel := len(structDescriptor.Fields) + 1
				byteBinding := &jsoniter.Binding{
					Field:     field.Field,
					FromNames: []string{"{jsonName}"},
					ToNames:   []string{"{jsonName}"},
					Encoder:   field.Encoder,
					Decoder:   &byteStringDecoder{},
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
		b := iter.ReadStringAsSlice()
		dst := make([]byte, len(b))
		copy(dst, b)
		*((*[]byte)(ptr)) = dst
	default:
		iter.ReportError("byteStringDecoder", "expected string or null")
	}
}
`
