package gen

import (
	"fmt"
	"reflect"
)

type writeRule uint8

const (
	writeNever writeRule = iota
	writeAlways
	writeAlwaysZeroIfNil
	writeIfMasked
	writeIfMaskedZeroIfNil
)

type setTest uint8

const (
	setTestNone setTest = iota
	setTestNotNil
	setTestNotEmpty
	setTestNotZero
)

type fieldWrite struct {
	rule writeRule
	test setTest
}

func decideFieldWrite(className string, fi fieldInfo, policy FieldPolicy, isVariant bool) fieldWrite {
	shape := fi.shape
	if getJsonName(fi) == "" && shape.kind != shapeOneof {
		return fieldWrite{rule: writeNever}
	}
	isRequired := policy.isRequired(className, fi.name)
	switch {
	case isRequired && isVariant && shape.kind == shapePointer:
		return fieldWrite{rule: writeIfMaskedZeroIfNil}
	case isRequired && shape.kind == shapePointer:
		return fieldWrite{rule: writeAlwaysZeroIfNil}
	case isRequired && !isVariant:
		return fieldWrite{rule: writeAlways}
	case shape.kind == shapePointer:
		return fieldWrite{rule: writeIfMasked, test: setTestNotNil}
	case isVariant:
		return fieldWrite{rule: writeIfMasked}
	case shape.kind == shapeOneof:
		return fieldWrite{rule: writeIfMasked, test: setTestNotNil}
	case shape.kind == shapeBytes || shape.kind == shapeSlice || shape.kind == shapeMap || shape.isStringScalar():
		return fieldWrite{rule: writeIfMasked, test: setTestNotEmpty}
	case shape.isNumberScalar():
		return fieldWrite{rule: writeIfMasked, test: setTestNotZero}
	}
	return fieldWrite{rule: writeIfMasked}
}

func (w fieldWrite) wrap(template, className, fieldName string, isVariant bool) string {
	if w.rule != writeIfMasked && w.rule != writeIfMaskedZeroIfNil {
		return template
	}
	mask := fmt.Sprintf("mask.In(\"%s.%s\")", className, fieldName)
	var test string
	switch w.test {
	case setTestNotNil:
		test = fmt.Sprintf("d.%s != nil", fieldName)
	case setTestNotEmpty:
		test = fmt.Sprintf("len(d.%s) != 0", fieldName)
	case setTestNotZero:
		test = fmt.Sprintf("d.%s != 0", fieldName)
	default:
		return fmt.Sprintf("{%% if %s %%}%s{%% endif %%}\n", mask, template)
	}
	if isVariant {
		return fmt.Sprintf("{%% if %s %%}{%% if %s %%}%s{%% endif %%}{%% endif %%}\n", mask, test, template)
	}
	return fmt.Sprintf("{%% if %s && %s %%}%s{%% endif %%}\n", test, mask, template)
}

func (w fieldWrite) withZeroIfNil(template string, fi fieldInfo, isBoolAsInt bool) string {
	if w.rule != writeAlwaysZeroIfNil && w.rule != writeIfMaskedZeroIfNil {
		return template
	}
	return fmt.Sprintf("{%% if d.%s != nil %%}%s{%% else %%}%s{%% endif %%}", fi.name, template, zeroValueLiteral(*fi.shape.elem, isBoolAsInt))
}

func zeroValueLiteral(shape fieldShape, isBoolAsInt bool) string {
	switch {
	case shape.kind == shapeScalar && shape.scalar == reflect.Bool:
		if isBoolAsInt {
			return "0"
		}
		return "false"
	case shape.isNumberScalar():
		return "0"
	case shape.isStringScalar():
		return `""`
	default:
		return "null"
	}
}
