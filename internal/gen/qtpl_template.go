package gen

import (
	"bytes"
	"errors"
	"fmt"
	"reflect"
	"strings"
)

type qtplEmitter struct {
	f           *srcFile
	named       namedPackages
	callMessage func(typeName, operand string) string
}

func (e *qtplEmitter) usesPackage(qualifier, body string) string {
	e.named[qualifier] = struct{}{}
	return body
}

var qtplImports = [][]goImport{
	{
		{"log", `"log"`},
		{"unsafe", `"unsafe"`},
	},
}

func (e *qtplEmitter) qtplImportClause() string {
	clause := importClause(qtplImports, e.named.has)
	if clause == "" {
		return ""
	}
	return "{% import (\n" + clause + "\n) %}\n"
}

func (e *qtplEmitter) structQTPLFile(className string) (string, error) {
	res, err := e.getWriteJSON(className)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(qtcFileContentTemplate, generateQtcName(className), className, res), nil
}

func parseJSONNameFromProtoTag(tag string) string {
	nameIndex := strings.Index(tag, "json=")
	if nameIndex == -1 {
		return ""
	}

	nameIndex += len("json=")

	comma := strings.IndexRune(tag[nameIndex:], ',')
	if comma == -1 {
		return ""
	}

	return tag[nameIndex : nameIndex+comma]
}

func parseNameFromProtoTag(tag string) string {
	nameIndex := strings.Index(tag, "name=")
	if nameIndex == -1 {
		return ""
	}

	nameIndex += len("name=")

	comma := strings.IndexRune(tag[nameIndex:], ',')
	if comma == -1 {
		return ""
	}

	return tag[nameIndex : nameIndex+comma]
}

func getJsonName(fi fieldInfo) string {
	jsonName := parseJSONNameFromProtoTag(fi.tag.Get("protobuf"))
	if jsonName != "" {
		return jsonName
	}

	jsonName = parseNameFromProtoTag(fi.tag.Get("protobuf"))
	if jsonName != "" {
		return jsonName
	}

	return strings.Replace(fi.tag.Get("json"), ",omitempty", "", -1)
}

func replaceMacros(template string, className string, fi fieldInfo, write fieldWrite, isVariant bool) string {
	template = write.wrap(template, className, fi.name, isVariant)
	template = strings.Replace(template, "{fieldName}", fi.name, -1)
	template = strings.Replace(template, "{className}", className, -1)
	return template
}

func (e *qtplEmitter) getWriteJSON(className string) (string, error) {
	isVariant := e.f.registry.isVariant(className)
	body, err := e.fieldTemplates(className, isVariant)
	if err != nil {
		return "", err
	}
	if isVariant {
		return dropSeparators(body), nil
	}

	var result bytes.Buffer
	result.WriteString("{\n")
	if strings.Contains(body, separatorPlaceholder) {
		result.WriteString("		{% code comma := false %}\n")
	}
	result.WriteString(writeSeparators(body))
	result.WriteString("	}")

	return result.String(), nil
}

func (e *qtplEmitter) fieldTemplates(className string, isVariant bool) (string, error) {
	var fields bytes.Buffer
	for fi := range e.f.registry.structByName(className).fieldsInOrder() {
		write := decideFieldWrite(className, fi, e.f.opts.Policy, isVariant)
		if write.rule == writeNever {
			continue
		}

		fieldTemplate, err := e.generateFieldTemplate(fi, getJsonName(fi), className, write, isVariant)
		if err != nil {
			return "", fmt.Errorf("error generating template for field %s: %w", fi.name, err)
		}

		fields.WriteString(replaceMacros(fieldTemplate, className, fi, write, isVariant))
	}
	return fields.String(), nil
}

func (e *qtplEmitter) generateFieldTemplate(fi fieldInfo, jsonName string, className string, write fieldWrite, isVariant bool) (string, error) {
	fieldName := formatFieldName(fi)
	template, err := e.generateInnerFieldTemplate(fi.shape, fieldName, className, fi)
	if err != nil {
		return "", err
	}
	template = write.withZeroIfNil(template, "d."+fi.name, fi, e.f.opts.IsBoolAsInt)
	if fi.shape.kind == shapeOneof && !isVariant {
		return template, nil
	}
	return formatTemplate(jsonName, dropSeparators(template), isVariant), nil
}

func formatFieldName(fi fieldInfo) string {
	if fi.shape.kind == shapePointer {
		return "*d." + fi.name
	}
	return qtplOperand(fi.shape, "d."+fi.name)
}

func qtplOperand(shape fieldShape, name string) string {
	if shape.kind == shapeMessage || shape.kind == shapeStructpb {
		return "&" + name
	}
	return name
}

func formatTemplate(jsonName, template string, isVariant bool) string {
	if jsonName != "" {
		template = `"` + jsonName + `":` + template
	}
	if isVariant {
		return separatorPlaceholder + template + separatorSetPlaceholder
	}
	return "\n\t\t\t" + separatorPlaceholder + "\n\t\t\t" + template + "\n\t\t\t" + separatorSetPlaceholder + "\n\t\t"
}

const (
	separatorPlaceholder    = "{separator}"
	separatorSetPlaceholder = "{separatorSet}"
)

func writeSeparators(template string) string {
	template = strings.ReplaceAll(template, separatorPlaceholder, "{% if comma %} , {% endif %}")
	return strings.ReplaceAll(template, separatorSetPlaceholder, "{% code comma = true %}")
}

func dropSeparators(template string) string {
	template = strings.ReplaceAll(template, separatorPlaceholder, "")
	return strings.ReplaceAll(template, separatorSetPlaceholder, "")
}

func (e *qtplEmitter) generateInnerFieldTemplate(shape fieldShape, fieldName string, className string, fi fieldInfo) (string, error) {
	if shape.kind == shapeOneof {
		var bb bytes.Buffer
		bb.WriteString("{% ")
		for i, variant := range e.f.registry.oneofOf(shape.typeName).variantsInOrder() {
			branch, err := e.variantBranch(i, variant)
			if err != nil {
				return "", err
			}
			bb.WriteString(fmt.Sprintf("if v%d, ok := %s.(*%s); ok %%}", i, fieldName, variant.wrapper))
			bb.WriteString(branch)
			bb.WriteString("			{% else")
		}

		bb.WriteString(" %}\n")
		// A oneof holding a variant this template does not know about means the
		// generated code is out of date with the schema. That is worth reporting, but
		// it is one field of one message: log it and emit nothing, the way the copy
		// already does. Calling log.Fatalf here killed the process in the middle of
		// serialising a response.
		bb.WriteString(e.usesPackage("log", fmt.Sprintf("				{%%code log.Printf(\"openrtb: unknown implementor for oneof field %[1]s, omitting it. Value: %%+v\", %[1]s) %%}\n", fieldName)))
		bb.WriteString("			{% endif %}")

		return bb.String(), nil
	}
	switch shape.kind {
	case shapeScalar:
		switch shape.scalar {
		case reflect.String:
			if e.f.rendersAsRawString(className, fi) {
				return replaceTemplate(rawStringQTPLFormatInnerTemplate, fieldName), nil
			}
			return replaceTemplate(stringQTPLFormatInnerTemplate, fieldName), nil
		case reflect.Bool:
			if e.f.opts.IsBoolAsInt {
				return replaceTemplate(boolToIntQTPLFormatInnerTemplate, fieldName), nil
			}
			return replaceTemplate(boolQTPLFormatInnerTemplate, fieldName), nil
		case reflect.Float32, reflect.Float64:
			return replaceTemplate(floatQTPLFormatInnerTemplate, fieldName), nil
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			return replaceTemplate(uintQTPLFormatInnerTemplate, fieldName), nil
		default:
			return replaceTemplate(intQTPLFormatInnerTemplate, fieldName), nil
		}
	case shapeBytes:
		if e.f.rendersBytesAsString(className, fi) {
			return e.usesPackage("unsafe", replaceTemplate(bytesStringQTPLFormatInnerTemplate, fieldName)), nil
		}
		return e.generateSliceTemplate(fieldShape{kind: shapeScalar, scalar: reflect.Uint8}, fieldName)
	case shapeSlice:
		return e.generateSliceTemplate(*shape.elem, fieldName)
	case shapeMessage, shapeStructpb:
		return e.generateStructTemplate(shape, fieldName), nil
	case shapePointer:
		return e.generateInnerFieldTemplate(*shape.elem, fieldName, className, fi)
	case shapeMap:
		return e.generateMapTemplate(shape, fieldName)
	default:
		return "", errors.New(shape.reason)
	}
}

func (e *qtplEmitter) variantBranch(i int, variant oneofVariant) (string, error) {
	body, err := e.fieldTemplates(variant.wrapper, true)
	if err != nil {
		return "", err
	}
	if body == "" {
		return fmt.Sprintf("\n				{%%= %s(v%d, mask) %%}\n", generateQtcName(variant.wrapper), i), nil
	}
	return fmt.Sprintf("{%% code d := v%d %%}\n				%s\n", i, strings.TrimSuffix(body, "\n")), nil
}

func replaceTemplate(template, fieldName string) string {
	return strings.ReplaceAll(template, "{fieldName}", fieldName)
}

func (e *qtplEmitter) generateElementTemplate(elem fieldShape, name string) (string, error) {
	template, err := e.generateInnerFieldTemplate(elem, qtplOperand(elem, name), "", fieldInfo{})
	if err != nil || !elem.isStructpbPointer() {
		return template, err
	}
	return strings.ReplaceAll(replaceTemplate(nullIfNilQTPLTemplate, name), "{nestedTemplate}", template), nil
}

func (e *qtplEmitter) generateSliceTemplate(elem fieldShape, fieldName string) (string, error) {
	nestedTemplate, err := e.generateElementTemplate(elem, "v")
	if err != nil {
		return "", err
	}

	template := replaceTemplate(sliceQTPLFormatInnerTemplate, fieldName)
	template = strings.ReplaceAll(template, "{totalVar}", totalVarOf(fieldName))
	template = strings.ReplaceAll(template, "{nestedTemplate}", nestedTemplate)
	return template, nil
}

func (e *qtplEmitter) generateStructTemplate(shape fieldShape, fieldName string) string {
	fieldName = strings.ReplaceAll(fieldName, "*", "")
	if shape.kind == shapeStructpb {
		return e.usesPackage("log", replaceTemplate(structpbQTPLFormatTemplate, fieldName))
	}
	if e.callMessage != nil {
		return e.callMessage(shape.typeName, fieldName)
	}
	result := replaceTemplate(structQTPLFormatInnerTemplate, fieldName)
	return strings.Replace(result, "{qtplFunc}", generateQtcName(shape.typeName), 1)
}

func (e *qtplEmitter) generateMapTemplate(shape fieldShape, fieldName string) (string, error) {
	key, value := *shape.key, *shape.elem

	keyTemplate, err := e.generateElementTemplate(key, "k")
	if err != nil {
		return "", err
	}

	if !key.isStringScalar() {
		keyTemplate = `"` + keyTemplate + `"`
	}

	valueTemplate, err := e.generateElementTemplate(value, "v")
	if err != nil {
		return "", err
	}

	template := replaceTemplate(mapQTPLFormatInnerTemplate, fieldName)
	template = strings.ReplaceAll(template, "{keyTemplate}", keyTemplate)
	template = strings.ReplaceAll(template, "{totalVar}", totalVarOf(fieldName))
	template = strings.ReplaceAll(template, "{valueTemplate}", valueTemplate)
	return template, nil
}

var totalVarReplacer = strings.NewReplacer("*", "", ".", "")

func totalVarOf(fieldName string) string {
	return "total" + totalVarReplacer.Replace(fieldName)
}

var intQTPLFormatInnerTemplate = `{%d= int({fieldName}) %}`
var uintQTPLFormatInnerTemplate = `{%dul= uint64({fieldName}) %}`

var stringQTPLFormatInnerTemplate = `{%q= {fieldName} %}`
var rawStringQTPLFormatInnerTemplate = `"{%s= {fieldName} %}"`

var bytesStringQTPLFormatInnerTemplate = `{%q= unsafe.String(unsafe.SliceData({fieldName}), len({fieldName})) %}`

var boolQTPLFormatInnerTemplate = `{% if {fieldName} %} true {% else %} false {% endif %}`
var boolToIntQTPLFormatInnerTemplate = `{% if {fieldName} %} 1 {% else %} 0 {% endif %}`

var floatQTPLFormatInnerTemplate = `{%f= float64({fieldName}) %}`

var sliceQTPLFormatInnerTemplate = `{% code {totalVar} := len({fieldName}) %}
			[
				{% for i, v := range {fieldName} %}
					{nestedTemplate}
					{% if i + 1 < {totalVar} %} , {% endif %}
				{% endfor %}
			]`

var nullIfNilQTPLTemplate = `{% if {fieldName} == nil %}null{% else %}{nestedTemplate}{% endif %}`

var structQTPLFormatInnerTemplate = `{%= {qtplFunc}({fieldName}, mask) %}`

var structpbQTPLFormatTemplate = `
			{% code
				extB, err := {fieldName}.MarshalJSON()
				if err != nil {
					log.Printf("cant marshal {fieldName} %v. Err: %s\n", {fieldName}, err)
				}
			%}
			{%z= extB %}
			{% code comma = true %}
`

var mapQTPLFormatInnerTemplate = `{
				{% code
                    {totalVar} := len({fieldName})
                    i := 0
                %}
				{% for k, v := range {fieldName} %}
					{keyTemplate}:{valueTemplate}
					{% code i++ %}
					{% if i < {totalVar} %} , {% endif %}
				{% endfor %}
			}`
var qtcFileContentTemplate = `
	{%% func %[1]s(d *%[2]s, mask FieldsMask) %%}
		%[3]s
	{%% endfunc %%}
`
