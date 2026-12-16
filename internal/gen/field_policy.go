package gen

import "fmt"

type renderMode int

const (
	renderEscaped renderMode = iota
	renderRaw
	renderBytesAsString
)

type FieldPolicy interface {
	isRequired(class, field string) bool
	render(class, field string) renderMode
}

type FieldSettings struct {
	Required            map[string][]string
	RawStrings          map[string][]string
	BytesAsStrings      map[string][]string
	IsAllBytesAsStrings bool
}

func NewFieldPolicy(s FieldSettings) FieldPolicy {
	return fieldPolicy{
		required:            fieldSets(s.Required),
		rawStrings:          fieldSets(s.RawStrings),
		bytesAsStrings:      fieldSets(s.BytesAsStrings),
		isAllBytesAsStrings: s.IsAllBytesAsStrings,
	}
}

type fieldPolicy struct {
	required            map[string]map[string]struct{}
	rawStrings          map[string]map[string]struct{}
	bytesAsStrings      map[string]map[string]struct{}
	isAllBytesAsStrings bool
}

func (p fieldPolicy) isRequired(class, field string) bool {
	return listed(p.required, class, field)
}

func (p fieldPolicy) render(class, field string) renderMode {
	if listed(p.rawStrings, class, field) {
		return renderRaw
	}
	if p.isAllBytesAsStrings || listed(p.bytesAsStrings, class, field) {
		return renderBytesAsString
	}
	return renderEscaped
}

func fieldSets(config map[string][]string) map[string]map[string]struct{} {
	if len(config) == 0 {
		return nil
	}
	sets := make(map[string]map[string]struct{}, len(config))
	for class, fields := range config {
		set := make(map[string]struct{}, len(fields))
		for _, field := range fields {
			set[field] = struct{}{}
		}
		sets[class] = set
	}
	return sets
}

func listed(sets map[string]map[string]struct{}, class, field string) bool {
	_, ok := sets[class][field]
	return ok
}

func (f *srcFile) validateRawStringFields() error {
	for className, fi := range f.registry.fieldsInOrder() {
		if fi.shape.holdsByteSlice() && f.opts.Policy.render(className, fi.name) == renderRaw {
			return fmt.Errorf("%s.%s is a []byte field asked to render as a raw string: raw strings apply to string fields only, so remove it from the raw string fields config", className, fi.name)
		}
	}
	return nil
}

func (f *srcFile) rendersAsRawString(className string, fi fieldInfo) bool {
	shape := fi.shape
	for shape.kind == shapePointer {
		shape = *shape.elem
	}
	return shape.isStringScalar() && f.opts.Policy.render(className, fi.name) == renderRaw
}

func (f *srcFile) rendersBytesAsString(className string, fi fieldInfo) bool {
	return fi.shape.holdsByteSlice() && f.opts.Policy.render(className, fi.name) == renderBytesAsString
}
