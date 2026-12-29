package gen

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// overlayPlan is the checked form of Options.Overlay.
//
// The overlay writers are a second set next to the plain ones rather than a parameter of
// them, so that serialising without an overlay costs exactly what it did. They are only
// written for the messages a root can reach.
type overlayPlan struct {
	indexed map[string]map[string]struct{} // root -> its indexed fields
	reached map[string]struct{}
}

func newOverlayPlan(reg *registry, config map[string][]string) (overlayPlan, error) {
	plan := overlayPlan{
		indexed: make(map[string]map[string]struct{}, len(config)),
		reached: make(map[string]struct{}),
	}
	for _, root := range slices.Sorted(maps.Keys(config)) {
		si := reg.structByName(root)
		if si == nil || reg.isVariant(root) {
			return overlayPlan{}, fmt.Errorf("overlay config names %s, which is not a message of the source", root)
		}
		plan.indexed[root] = make(map[string]struct{}, len(config[root]))
		for _, name := range config[root] {
			i := slices.IndexFunc(si.fields, func(fi fieldInfo) bool { return fi.name == name })
			if i < 0 {
				return overlayPlan{}, fmt.Errorf("overlay config names %s.%s, which is not a field of the message", root, name)
			}
			if !isMessageList(si.fields[i].shape) {
				return overlayPlan{}, fmt.Errorf("overlay config names %s.%s, which is not a slice of pointers to messages", root, name)
			}
			plan.indexed[root][name] = struct{}{}
		}
		plan.reach(reg, root)
	}
	return plan, nil
}

func (p overlayPlan) reach(reg *registry, message string) {
	if _, ok := p.reached[message]; ok {
		return
	}
	p.reached[message] = struct{}{}
	for fi := range reg.structByName(message).fieldsInOrder() {
		p.reachShape(reg, fi.shape)
	}
}

func (p overlayPlan) reachShape(reg *registry, shape fieldShape) {
	if shape.kind == shapeOneof {
		for _, variant := range reg.oneofOf(shape.typeName).variantsInOrder() {
			if variant.hasValue {
				p.reachShape(reg, variant.value.shape)
			}
		}
		return
	}
	if message, ok := messageIn(shape); ok {
		p.reach(reg, message)
	}
}

func (p overlayPlan) isEnabled() bool { return len(p.indexed) > 0 }

func (p overlayPlan) isRoot(message string) bool {
	_, ok := p.indexed[message]
	return ok
}

func (p overlayPlan) isReached(message string) bool {
	_, ok := p.reached[message]
	return ok
}

func (p overlayPlan) isIndexed(message, field string) bool {
	return listed(p.indexed, message, field)
}

// messageIn returns the message a field holds, directly, behind a pointer or as the
// element of a slice or a map.
func messageIn(shape fieldShape) (string, bool) {
	switch shape.kind {
	case shapeMessage:
		return shape.typeName, true
	case shapePointer, shapeSlice, shapeMap:
		return messageIn(*shape.elem)
	}
	return "", false
}

func isMessageList(shape fieldShape) bool {
	return shape.kind == shapeSlice && shape.elem.isMessagePointer()
}

func overlayQtcName(className string) string {
	return generateQtcName(className) + "WithOverlay"
}

func generateOverlayMethod(className string) string {
	return strings.NewReplacer("{className}", className, "{qtcName}", generateQtcName(className),
		"{overlayQtcName}", overlayQtcName(className)).Replace(overlayMethodTemplate)
}

// structOverlayQTPL writes the overlay writer of a message. Every field is first read into
// a local variable through the overlay, and from there on handled as the plain writer
// handles the field itself.
func (e *qtplEmitter) structOverlayQTPL(className string) (string, error) {
	var body strings.Builder
	for fi := range e.f.registry.structByName(className).fieldsInOrder() {
		write := decideFieldWrite(className, fi, e.f.opts.Policy, false)
		if write.rule == writeNever {
			continue
		}

		var (
			field string
			err   error
		)
		switch {
		case fi.shape.kind == shapeOneof:
			field, err = e.overlayOneof(fi)
		case e.f.overlay.isIndexed(className, fi.name):
			field = overlayIndexedList(fi, write)
		default:
			field, err = e.overlayField(className, fi, write)
		}
		if err != nil {
			return "", fmt.Errorf("error generating overlay template for field %s: %w", fi.name, err)
		}
		body.WriteString(field)
	}

	content := body.String()
	comma := ""
	if strings.Contains(content, separatorPlaceholder) {
		comma = "\t\t{% code comma := false %}\n"
	}
	return fmt.Sprintf(overlayFuncTemplate, overlayQtcName(className), className, comma, writeSeparators(content)), nil
}

func (e *qtplEmitter) overlayField(className string, fi fieldInfo, write fieldWrite) (string, error) {
	local := "f" + fi.name
	value, err := e.overlayValue(className, fi, local, write)
	if err != nil {
		return "", err
	}
	field := formatTemplate(getJsonName(fi), value, false)
	if test := write.testOf(local); test != "" {
		field = "{% if " + test + " %}" + field + "{% endif %}"
	}
	read := fmt.Sprintf("overlaid(overlay, index, path, \"%[1]s\", d.%[1]s)", fi.name)
	if fi.shape.isMessagePointer() {
		read = fmt.Sprintf("overlaidMessage(overlay, index, path, \"%[1]s\", d.%[1]s, &empty%[2]s)", fi.name, fi.shape.elem.typeName)
	}
	return fmt.Sprintf("{%% code %s := %s %%}\n%s\n", local, read, field), nil
}

// overlayValue writes the value held in local, a variable of the type of the field.
func (e *qtplEmitter) overlayValue(className string, fi fieldInfo, local string, write fieldWrite) (string, error) {
	operand := qtplOperand(fi.shape, local)
	if fi.shape.kind == shapePointer {
		operand = "*" + local
	}

	nested := *e
	nested.callMessage = func(typeName, operand string) string {
		return fmt.Sprintf("{%% if %[1]sTouched %%}{%%= %[2]s(%[4]s, overlay, index, %[1]sPath) %%}{%% else %%}{%%= %[3]s(%[4]s, FieldsMasksZero) %%}{%% endif %%}",
			local, overlayQtcName(typeName), generateQtcName(typeName), operand)
	}
	value, err := nested.generateInnerFieldTemplate(fi.shape, operand, className, fi)
	if err != nil {
		return "", err
	}
	value = write.withZeroIfNil(value, local, fi, e.f.opts.IsBoolAsInt)
	if _, ok := messageIn(fi.shape); ok {
		value = fmt.Sprintf("{%% code %[1]sPath := append(path, \".%[2]s\"...) %%}{%% code %[1]sTouched := overlay.Touched(index, %[1]sPath) %%}%[3]s",
			local, fi.name, value)
	}
	return value, nil
}

// overlayOneof asks the overlay about the member the oneof holds, not about the oneof
// itself, which has no path of its own. Dropping the member leaves the oneof empty. For a
// oneof that holds nothing an OverlayOneofFiller picks the member to write.
//
// A oneof holds nothing when it is nil, and when it holds the wrapper of a message that
// is not set, as code that builds a message can leave it: nothing is written for either.
// The second is told from a member that is there only for an overlay that fills oneofs,
// so that any other overlay is asked exactly what it was asked before.
func (e *qtplEmitter) overlayOneof(fi fieldInfo) (string, error) {
	variants := e.f.registry.oneofOf(fi.shape.typeName).variantsInOrder()

	var filled strings.Builder
	for i, variant := range variants {
		if !variant.hasValue {
			continue
		}
		source := fmt.Sprintf("empty%s.%s", variant.wrapper, variant.value.name)
		if variant.value.shape.isMessagePointer() {
			source = "&empty" + variant.value.shape.elem.typeName
		}
		member, isWritten, err := e.overlayMember(i, variant, source)
		if err != nil {
			return "", err
		}
		if !isWritten {
			continue
		}
		keyword := "elseif"
		if filled.Len() == 0 {
			keyword = "if"
		}
		fmt.Fprintf(&filled, "\t\t\t\t{%% %s filler.FillOneof(index, append(path, \".%s\"...)) %%}%s\n", keyword, variant.value.name, member)
	}

	var held strings.Builder
	keyword := "if"
	for i, variant := range variants {
		source, test := "", "ok"
		if variant.hasValue {
			source = fmt.Sprintf("v%d.%s", i, variant.value.name)
			if filled.Len() > 0 && variant.value.shape.isMessagePointer() {
				test = fmt.Sprintf("ok && (%s != nil || !fillsOneofs(overlay))", source)
			}
		}
		member, _, err := e.overlayMember(i, variant, source)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&held, "{%% %s v%d, ok := d.%s.(*%s); %s %%}\n\t\t\t\t%s\n\t\t\t", keyword, i, fi.name, variant.wrapper, test, member)
		keyword = "elseif"
	}
	unknown := e.usesPackage("log", fmt.Sprintf("\t\t\t\t{%%code log.Printf(\"openrtb: unknown implementor for oneof field d.%[1]s, omitting it. Value: %%+v\", d.%[1]s) %%}\n", fi.name))

	if filled.Len() == 0 {
		return fmt.Sprintf("{%% if d.%s != nil %%}%s{%% else %%}\n%s\t\t\t{%% endif %%}{%% endif %%}\n", fi.name, held.String(), unknown), nil
	}
	return fmt.Sprintf("%s{%% elseif filler, ok := overlay.(OverlayOneofFiller); ok %%}\n%s\t\t\t\t{%% endif %%}\n\t\t\t{%% elseif d.%s != nil %%}\n%s\t\t\t{%% endif %%}\n",
		held.String(), filled.String(), fi.name, unknown), nil
}

// overlayMember writes the member of a oneof read from source, and reports whether the
// overlay has a say in it: a member that is never written, or has no value, is left to the
// plain writer of its wrapper.
func (e *qtplEmitter) overlayMember(i int, variant oneofVariant, source string) (string, bool, error) {
	empty := fmt.Sprintf("{%%= %s(v%d, FieldsMasksZero) %%}", generateQtcName(variant.wrapper), i)
	if !variant.hasValue {
		return empty, false, nil
	}
	write := decideFieldWrite(variant.wrapper, variant.value, e.f.opts.Policy, true)
	if write.rule == writeNever {
		return empty, false, nil
	}

	local := fmt.Sprintf("m%d", i)
	value, err := e.overlayValue(variant.wrapper, variant.value, local, write)
	if err != nil {
		return "", false, err
	}
	test := "ok"
	if set := write.testOf(local); set != "" {
		test += " && " + set
	}
	return fmt.Sprintf("{%% if %s, ok := overlaidMember(overlay, index, path, \"%s\", %s); %s %%}%s{%% endif %%}",
		local, variant.value.name, source, test, formatTemplate(variant.jsonName, value, true)), true, nil
}

// overlayIndexedList writes a list whose elements the overlay tells apart. The bracket is
// opened by the first element that stays, as only then it is known that one does.
func overlayIndexedList(fi fieldInfo, write fieldWrite) string {
	typeName := fi.shape.elem.elem.typeName
	open := separatorPlaceholder + ` "` + getJsonName(fi) + `":[ ` + separatorSetPlaceholder
	end := "{% if f{field}Open %} ] {% endif %}"
	if write.rule == writeAlways { // a required list is written even when it is empty
		end = "{% if !f{field}Open %}{open}{% endif %} ]"
	}
	return strings.NewReplacer(
		"{field}", fi.name,
		"{open}", open,
		"{elem}", typeName,
		"{overlayFunc}", overlayQtcName(typeName),
		"{plainFunc}", generateQtcName(typeName),
	).Replace(strings.Replace(overlayIndexedListTemplate, "{end}", end, 1))
}

const overlayFuncTemplate = `
	{%% func %[1]s(d *%[2]s, overlay Overlay, index int, path []byte) %%}
		{
%[3]s%[4]s	}
	{%% endfunc %%}
`

const overlayIndexedListTemplate = `{% code f{field} := overlaid(overlay, index, path, "{field}", d.{field}) %}
{% code f{field}Touched := overlay.Touched(index, append(path, ".{field}"...)) %}
{% code f{field}Open := false %}
{% for i, v := range f{field} %}
			{% code
				elemPath := append(path[len(path):], "{elem}"...)
				isElemTouched := false
				if f{field}Touched {
					if action, _ := overlay.Lookup(i, elemPath); action == OverlayDrop {
						continue
					}
					isElemTouched = overlay.Touched(i, elemPath)
				}
			%}
			{% if f{field}Open %} , {% else %}{% code f{field}Open = true %}{open}{% endif %}
			{% if isElemTouched %}{%= {overlayFunc}(v, overlay, i, elemPath) %}{% else %}{%= {plainFunc}(v, FieldsMasksZero) %}{% endif %}
{% endfor %}
{end}
`

const overlayMethodTemplate = `
// WriteJSONWithOverlay serialises dst into w with the changes of overlay, without copying
// or modifying dst. The output is that of a copy with the same changes made; a nil overlay
// changes nothing. dst must not be modified during the call.
func (dst *{className}) WriteJSONWithOverlay(w io.Writer, overlay Overlay) {
	if overlay == nil {
		write{qtcName}(w, dst, FieldsMasksZero)
		return
	}
	buf := overlayPathPool.Get().(*[]byte)
	path := append((*buf)[:0], "{className}"...)
	write{overlayQtcName}(w, dst, overlay, -1, path)
	*buf = path
	overlayPathPool.Put(buf)
}
`

const overlayRuntimeTemplate = `
// OverlayAction is what an Overlay does with a field.
type OverlayAction uint8

const (
	// OverlayKeep means the field is written as it is.
	OverlayKeep OverlayAction = iota
	// OverlayDrop means the field is written as if it was not set.
	OverlayDrop
	// OverlaySet means the replacement value is written.
	OverlaySet
	// OverlayCreate is OverlayKeep for a field that holds a message, with one difference:
	// a message that is not set is written as an empty one, and the overlay is asked about
	// each of its fields, so OverlaySet can fill them. Touched has to report such a message
	// as touched. It does not fill a oneof that holds nothing, see OverlayOneofFiller.
	OverlayCreate
)

// Overlay changes a message while it is serialised, see WriteJSONWithOverlay.
//
// A field is named by its path, e.g. "BidRequest.Device.Geo.Country", so the same message
// in two places is told apart. index is -1, except inside the elements of an indexed list:
// there it is the position of the element, and the path starts anew from the type of the
// element, e.g. "BidRequest_Imp.Bidfloor". The elements of other lists share one path.
//
// path is only valid during the call and must not be modified. One Overlay may be asked
// from several goroutines at once if it is used to serialise from several.
type Overlay interface {
	// Touched reports whether the message or list at path, or anything below it, may
	// change. When it does not, everything below is written without further questions.
	Touched(index int, path []byte) bool

	// Lookup returns what to do with the field at path. It is asked before the field is
	// checked for being set, so OverlaySet can fill a field the message does not have. It
	// is not asked about anything inside a message that was dropped, or that is not set
	// and not made by OverlayCreate.
	//
	// For OverlaySet the pointer leads to a value of the type of the field: for Tmax *int32
	// it is a **int32. The value is only read. For an element of an indexed list only
	// OverlayDrop has an effect.
	Lookup(index int, path []byte) (OverlayAction, unsafe.Pointer)
}

// OverlayOneofFiller lets an Overlay fill a oneof the message left empty. It is optional:
// without it an empty oneof stays empty and the overlay is not asked about its members.
type OverlayOneofFiller interface {
	// FillOneof is asked about each member of a oneof that holds nothing, with the path
	// of the member. The first member it returns true for is written as if the oneof held
	// it with its zero value, an empty message for a message: Lookup is asked about it
	// and, for a message that Touched reports, about each of its fields. The other members
	// are not asked about.
	//
	// A oneof holds nothing when it is nil, and when the member it holds is a message
	// that is not set, a Site member with no site in it: nothing is written for either.
	FillOneof(index int, path []byte) bool
}

// fillsOneofs reports whether the overlay is an OverlayOneofFiller.
func fillsOneofs(overlay Overlay) bool {
	_, ok := overlay.(OverlayOneofFiller)
	return ok
}

// overlayPathPool holds pointers, as putting a slice into a pool allocates.
var overlayPathPool = sync.Pool{
	New: func() any {
		buf := make([]byte, 0, capSliceBytePool)
		return &buf
	},
}

// overlaid returns the value to write for a field: its own, a replacement, or the zero
// value for a dropped field.
func overlaid[T any](overlay Overlay, index int, path []byte, field string, value T) T {
	value, _ = overlaidMember(overlay, index, path, field, value)
	return value
}

// overlaidMember is overlaid for the member of a oneof, where dropped differs from zero.
func overlaidMember[T any](overlay Overlay, index int, path []byte, field string, value T) (T, bool) {
	path = append(path, '.')
	action, replacement := overlay.Lookup(index, append(path, field...))
	switch action {
	case OverlayDrop:
		var zero T
		return zero, false
	case OverlaySet:
		return *(*T)(replacement), true
	}
	return value, true
}

// overlaidMessage is overlaid for a pointer to a message, which OverlayCreate makes point
// to empty when the message is not set.
func overlaidMessage[T any](overlay Overlay, index int, path []byte, field string, value, empty *T) *T {
	path = append(path, '.')
	action, replacement := overlay.Lookup(index, append(path, field...))
	switch action {
	case OverlayDrop:
		return nil
	case OverlaySet:
		return *(**T)(replacement)
	case OverlayCreate:
		if value == nil {
			return empty
		}
	}
	return value
}
`
