package gen

import (
	"bytes"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
)

type srcFile struct {
	content     []byte
	packageName string
	registry    *registry
	opts        Options
	overlay     overlayPlan
	strict      map[string]struct{}
}

func (f *srcFile) init() error {
	reg, err := buildRegistryFromAST(f.content)
	if err != nil {
		return fmt.Errorf("build registry: %w", err)
	}
	if err := reg.rejectUnsupportedFields(); err != nil {
		return err
	}
	f.registry = reg
	f.packageName = reg.packageName
	if err := f.validateRawStringFields(); err != nil {
		return err
	}
	f.overlay, err = newOverlayPlan(reg, f.opts.Overlay)
	if err != nil {
		return err
	}
	f.strict, err = strictOneofs(reg, f.opts.StrictOneofs)
	return err
}

func (f *srcFile) structureFile() (string, error) {
	var result bytes.Buffer
	var body bytes.Buffer
	for className := range f.registry.structNames() {
		si := f.registry.structByName(className)
		if f.opts.HasCopyFunctions {
			isVariant := f.registry.isVariant(className)
			copyFunction, err := f.getCopyFromImplementation(className, si)
			if err != nil {
				return "", err
			}
			body.WriteString(generateCopyFunction(className, string(copyFunction), isVariant))

			filterFunction, err := f.getFilterImplementation(className, si)
			if err != nil {
				return "", err
			}
			body.WriteString(generateFilterFunction(className, string(filterFunction), isVariant))
		}
		body.WriteString(generateMarshalJsonFile(className))
		if f.overlay.isRoot(className) {
			body.WriteString(generateOverlayMethod(className))
		}
		body.WriteString(generateGetValueUnsafePointerMethod(className, si))
	}

	result.WriteString(strings.Replace(structureFileTemplate, "{packageName}", f.packageName, 1))
	result.WriteString("\nvar fieldTypeMap = map[string]reflect.Type{\n")
	result.Write(f.fieldTypes())
	result.WriteString("\n}\n")
	result.WriteString(getTypeMapMethodTemplate)
	result.WriteString(f.generateOneofVariants())
	result.WriteString(f.emptyMessages())
	if f.overlay.isEnabled() {
		result.WriteString(overlayRuntimeTemplate)
	}
	result.Write(body.Bytes())
	return writeImports([]byte(hoistByteLiterals(result.String())), structureImports...)
}

func (f *srcFile) fieldTypes() []byte {
	var types bytes.Buffer
	for className, fi := range f.registry.fieldsInOrder() {
		if types.Len() > 0 {
			types.WriteByte('\n')
		}
		fmt.Fprintf(&types, "\t\"%[1]s.%[2]s\": reflect.TypeOf(%[1]s{}.%[2]s),", className, fi.name)

		// A oneof is held in an interface field, so reflect.TypeOf on it yields
		// nil and its members get no entry of their own. The copy addresses those
		// members by name, so register each one under the type of the wrapper's
		// inner field — the type the copy actually hands to the redefiner.
		if fi.shape.kind != shapeOneof {
			continue
		}
		for _, variant := range f.registry.oneofOf(fi.shape.typeName).variantsInOrder() {
			if !variant.hasValue {
				continue
			}
			fmt.Fprintf(&types, "\n\t\"%[1]s.%[2]s\": reflect.TypeOf(%[3]s{}.%[2]s),", className, variant.value.name, variant.wrapper)
		}
	}
	return types.Bytes()
}

// emptyMessages declares the shared empty messages and oneof wrappers that missing ones
// are created from. Package-level, so that creating one does not allocate.
func (f *srcFile) emptyMessages() string {
	needed := make(map[string]struct{})
	for className, fi := range f.registry.fieldsInOrder() {
		if f.registry.isVariant(className) || !(f.opts.HasCopyFunctions || f.overlay.isReached(className)) {
			continue
		}
		switch {
		case fi.shape.isMessagePointer():
			needed[fi.shape.elem.typeName] = struct{}{}
		case fi.shape.kind == shapeOneof:
			for _, variant := range f.registry.oneofOf(fi.shape.typeName).variantsInOrder() {
				if !variant.hasValue {
					continue
				}
				needed[variant.wrapper] = struct{}{}
				if variant.value.shape.isMessagePointer() {
					needed[variant.value.shape.elem.typeName] = struct{}{}
				}
			}
		}
	}
	if len(needed) == 0 {
		return ""
	}

	var decls strings.Builder
	decls.WriteString("\n// The messages RedefineCreate and OverlayCreate start from, and the members an empty\n// oneof is filled from. They are only read.\nvar (\n")
	for _, name := range slices.Sorted(maps.Keys(needed)) {
		fmt.Fprintf(&decls, "\tempty%[1]s %[1]s\n", name)
	}
	decls.WriteString(")\n")
	return decls.String()
}

var byteLiteralReg = regexp.MustCompile(`\[\]byte\("([^"\\]*)"\)`)

// hoistByteLiterals replaces every []byte("literal") in the generated source with a
// package-level variable holding the same bytes.
//
// Converting a string to []byte allocates unless the compiler can prove the slice
// does not outlive the call. Almost every one of these is handed to a method on the
// FieldRedefiner or FieldModifier interface, and the compiler cannot see through a
// dynamic dispatch, so it has to assume the callee keeps the slice. Each conversion
// was therefore a heap allocation, once per field, on every copy — for the OpenRTB
// model, 87% of everything a copy allocated.
//
// The rewrite is applied to the assembled file rather than to each template, because
// the literals are emitted from a dozen places and a template added later would
// quietly miss out.
//
// Note that the hoisted slices are shared, mutable state: a FieldRedefiner that
// writes through the field argument now corrupts it for every later call. Nothing
// does, and the interface documents the argument as read-only, but the failure mode
// changed from harmless to global.
func hoistByteLiterals(src string) string {
	idents := map[string]string{}
	taken := map[string]bool{}

	patched := byteLiteralReg.ReplaceAllStringFunc(src, func(match string) string {
		literal := byteLiteralReg.FindStringSubmatch(match)[1]
		if ident, ok := idents[literal]; ok {
			return ident
		}

		ident := "byteLit" + sanitiseForIdent(literal)
		for n := 2; taken[ident]; n++ {
			ident = fmt.Sprintf("byteLit%s%d", sanitiseForIdent(literal), n)
		}
		idents[literal] = ident
		taken[ident] = true
		return ident
	})

	if len(idents) == 0 {
		return patched
	}

	literals := make([]string, 0, len(idents))
	for literal := range idents {
		literals = append(literals, literal)
	}
	sort.Strings(literals)

	var decls strings.Builder
	decls.WriteString("\n// Field names and path segments, converted once rather than on every call.\n")
	decls.WriteString("// See hoistByteLiterals in the generator for why.\nvar (\n")
	for _, literal := range literals {
		fmt.Fprintf(&decls, "\t%s = []byte(%q)\n", idents[literal], literal)
	}
	decls.WriteString(")\n")

	return patched + decls.String()
}

// sanitiseForIdent turns a literal into something usable in an identifier. The
// literals are Go field names, message names, and path segments like ".Imp", so a
// leading dot is the only character that needs mapping.
func sanitiseForIdent(literal string) string {
	var b strings.Builder
	for _, r := range literal {
		switch {
		case r == '.':
			b.WriteString("Dot")
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		default:
			fmt.Fprintf(&b, "_%x", r)
		}
	}
	if b.Len() == 0 {
		return "Empty"
	}
	return b.String()
}

// generateOneofVariants emits, for every message that carries a oneof, the concrete
// wrappers that oneof can hold.
//
// A oneof lives in an interface field, and nothing at run time can enumerate the
// implementors of an unexported interface. Without this, any schema walk — building
// a field dictionary, indexing addressable paths — stops at the oneof and never sees
// the fields behind it. The generator knows the implementors, so it writes them down.
func (f *srcFile) generateOneofVariants() string {
	var entries []string
	for className, fi := range f.registry.fieldsInOrder() {
		if fi.shape.kind != shapeOneof {
			continue
		}
		var variants []string
		for _, variant := range f.registry.oneofOf(fi.shape.typeName).variantsInOrder() {
			variants = append(variants, fmt.Sprintf("\t\tfunc() any { return &%s{} },", variant.wrapper))
		}
		if len(variants) == 0 {
			continue
		}
		entries = append(entries, fmt.Sprintf("\t\"%s.%s\": {\n%s\n\t},",
			className, fi.name, strings.Join(variants, "\n")))
	}

	if len(entries) == 0 {
		return oneofVariantsEmptyTemplate
	}
	return fmt.Sprintf(oneofVariantsTemplate, strings.Join(entries, "\n"))
}

var structureImports = [][]goImport{
	{
		{"bytes", "\t\"bytes\""},
		{"errors", "\t\"errors\""},
		{"fmt", "\t\"fmt\""},
		{"io", "\t\"io\""},
		{"log", "\t\"log\""},
		{"reflect", "\t\"reflect\""},
		{"strconv", "\t\"strconv\""},
		{"sync", "\t\"sync\""},
		{"unsafe", "\t\"unsafe\""},
	},
	{
		{"proto", "\t\"github.com/golang/protobuf/proto\""},
		{"structpb", "\tstructpb \"github.com/golang/protobuf/ptypes/struct\""},
	},
}

func (f *srcFile) qtplFile() (string, error) {
	e := qtplEmitter{f: f, named: namedPackages{}}

	var bb bytes.Buffer
	for sName := range f.registry.structNames() {
		qb, err := e.structQTPLFile(sName)
		if err != nil {
			return "", fmt.Errorf("build qtpl for %s: %w", sName, err)
		}

		bb.WriteString(qb)
		if !f.overlay.isReached(sName) {
			continue
		}
		overlaid, err := e.structOverlayQTPL(sName)
		if err != nil {
			return "", fmt.Errorf("build overlay qtpl for %s: %w", sName, err)
		}
		bb.WriteString(overlaid)
	}

	content := bb.String()

	result := strings.Replace(qtcFileTemplate, importPlaceholder, e.qtplImportClause(), 1)
	return strings.Replace(result, "{content}", content, -1), nil
}

func newSrcFile(b []byte, opts Options) (*srcFile, error) {
	if opts.Policy == nil {
		opts.Policy = fieldPolicy{}
	}
	f := &srcFile{
		content: b,
		opts:    opts,
	}
	if err := f.init(); err != nil {
		return nil, err
	}
	return f, nil
}

var qtcFileTemplate = `{% stripspace %}
{imports}{content}

{% endstripspace %}
`

var structureFileTemplate = `
package {packageName}

import (
)

var DefaultFieldsRedefiner = &NoOpFieldRedefiner{}

// RedefineResult tells the copy what a FieldRedefiner did with a field.
//
// A plain bool cannot express this: for an ordinary field "I wrote a replacement"
// and "leave this out" have the same effect, but for a member of a oneof they do
// not. Setting it means the copy has to wrap the new value back into the oneof,
// while dropping it means leaving the oneof empty, and the copy cannot tell those
// apart from a single bool.
type RedefineResult uint8

const (
	// RedefineKeep means the redefiner did not touch dst, so the field is copied
	// from src as usual.
	RedefineKeep RedefineResult = iota
	// RedefineSet means the redefiner wrote a replacement value into dst.
	RedefineSet
	// RedefineDrop means the field must be left at its zero value.
	RedefineDrop
	// RedefineCreate is RedefineKeep for a field that holds a message, with one
	// difference: a message src does not have is copied from an empty one, and the
	// redefiner is asked about each of its fields, so it can set them. A message src
	// does have is copied as one that is touched, without sharing it.
	//
	// It is for a single message only: a list or a map is left at its zero value, as
	// with RedefineDrop. Nor does it fill a oneof that holds nothing, which is up to a
	// OneofFiller: the oneof has to get one member and no other.
	RedefineCreate
)

// FieldRedefiner redefines a field's value while a message is being copied.
// Parameters:
//   - typ: A type string, for example "BidRequest_Device_UserAgent.Browsers".
//     It encodes both the structure name and the field name (see GetType).
//   - path: The path from the main object to the target object, e.g., "BidRequest.Device.Sua".
//   - field: The field name within the structure, e.g., "Browsers".
//   - src: Pointer to the source value.
//   - dst: Pointer to the destination value.
//
// Write to dst only when returning RedefineSet. src is read-only: inside a message made
// by RedefineCreate it points into an empty message every copy shares.
//
// path and field are read-only, and must not be retained past the call. field is a
// shared slice created once at package initialisation — writing through it corrupts
// every later call in the process — and path is a slice of a pooled buffer the copy
// reuses and overwrites as it descends. Copy either one if you need it afterwards.
type FieldRedefiner interface {
	Redefine(typ string, path, field []byte, src unsafe.Pointer, dst unsafe.Pointer) RedefineResult
}

// SubtreeSharer lets a copy skip whole subtrees the redefiner will not touch.
//
// A FieldRedefiner is asked about one field at a time, so the copy has no way to
// know that nothing under BidRequest.Device will be redefined and clones the entire
// subtree to find out. A redefiner driven by a set of rules does know, and answering
// here lets the copy share those subtrees with the source instead: for a rule set
// that only rewrites imp.bidfloor, that is the difference between cloning the whole
// request and cloning three impressions.
//
// Implementing it is optional; a redefiner that does not is treated as touching
// everything, which is what Copy and CopyFrom rely on to stay deep copies.
//
// Shared subtrees alias the source. A copy produced this way must be treated as
// read-only below the fields the rules touch — mutating it changes the original and
// every other copy taken from it.
type SubtreeSharer interface {
	// SubtreeTouched reports whether any field at or below path+field may be
	// redefined. It must be conservative: returning true always is correct, and
	// returning false for a subtree that is then redefined silently corrupts the
	// source.
	SubtreeTouched(path, field []byte) bool
}

// OneofFiller is an optional interface of a redefiner that picks a member for an empty
// oneof. Without it an empty oneof stays empty.
type OneofFiller interface {
	// FillOneof is asked about each member until it returns true. That member is then
	// copied as if it were set but empty. A member holding a nil message counts as empty.
	FillOneof(path, member []byte) bool
}

// oneofFiller returns redefiner as a OneofFiller, if it is one.
func oneofFiller(redefiner FieldRedefiner) (OneofFiller, bool) {
	filler, ok := redefiner.(OneofFiller)
	return filler, ok
}

// shareSubtree reports whether the copy may alias this subtree instead of cloning it.
func shareSubtree(redefiner FieldRedefiner, path, field []byte) bool {
	sharer, ok := redefiner.(SubtreeSharer)
	return ok && !sharer.SubtreeTouched(path, field)
}

// orEmpty returns message, or empty when the source does not have it.
func orEmpty[T any](message, empty *T) *T {
	if message == nil {
		return empty
	}
	return message
}

type NoOpFieldRedefiner struct{}

func (m *NoOpFieldRedefiner) Redefine(typ string, path, field []byte, src unsafe.Pointer, dst unsafe.Pointer) RedefineResult {
	return RedefineKeep
}

// FieldModifier defines in-place field modification operations.
//
// As with FieldRedefiner, path and field are read-only and must not be retained past
// the call: field is shared across every call in the process, and path is a slice of
// a pooled buffer that is overwritten as the walk descends.
type FieldModifier interface {
	// Keep returns true if field should be kept, false if it should be zeroed
	Keep(path, field []byte) bool
}

// ZeroValue sets field to zero value based on its type
func ZeroValue(ptr unsafe.Pointer, typ reflect.Type) {
	if typ == nil {
		return
	}
	switch typ.Kind() {
	case reflect.Ptr, reflect.Map:
		// One word each, so clearing the pointer is the whole value.
		*(*unsafe.Pointer)(ptr) = nil
	case reflect.Slice, reflect.Interface, reflect.Struct:
		// These are several words wide. A slice is data, len and cap; clearing only
		// the data pointer left a slice that reported its old length over nil
		// memory, so reading it crashed. An interface is a type word and a data
		// word. Let reflect write the whole zero value rather than guess at the
		// layout.
		reflect.NewAt(typ, ptr).Elem().SetZero()
	case reflect.String:
		*(*string)(ptr) = ""
	case reflect.Bool:
		*(*bool)(ptr) = false
	case reflect.Int:
		*(*int)(ptr) = 0
	case reflect.Int8:
		*(*int8)(ptr) = 0
	case reflect.Int16:
		*(*int16)(ptr) = 0
	case reflect.Int32:
		*(*int32)(ptr) = 0
	case reflect.Int64:
		*(*int64)(ptr) = 0
	case reflect.Uint:
		*(*uint)(ptr) = 0
	case reflect.Uint8:
		*(*uint8)(ptr) = 0
	case reflect.Uint16:
		*(*uint16)(ptr) = 0
	case reflect.Uint32:
		*(*uint32)(ptr) = 0
	case reflect.Uint64:
		*(*uint64)(ptr) = 0
	case reflect.Float32:
		*(*float32)(ptr) = 0
	case reflect.Float64:
		*(*float64)(ptr) = 0
	}
}

// filterStructpbStruct filters structpb.Struct fields in-place
func filterStructpbStruct(s *structpb.Struct, modifier FieldModifier, basePath []byte) {
	if s == nil || s.Fields == nil {
		return
	}
	for key := range s.Fields {
		keyBytes := []byte(key)
		if !modifier.Keep(basePath, keyBytes) {
			delete(s.Fields, key)
			continue
		}
		// Recursive filtering for nested structs
		if val := s.Fields[key]; val != nil {
			if nested := val.GetStructValue(); nested != nil {
				nestedPath := append(basePath, []byte(".")...)
				nestedPath = append(nestedPath, keyBytes...)
				filterStructpbStruct(nested, modifier, nestedPath)
			}
		}
	}
}

// capSliceBytePool is the initial capacity of the pooled path buffers.
//
// This used to be a flag.Uint registered at package level. A generated library must
// not put flags in the global flag set: the value leaks into the command line of
// every importing binary, and since every package generated by json-stream used the
// same flag name, a binary importing two of them panicked at startup with
// "flag redefined: capSliceBytePool". Callers that need a different size can set it
// from their own configuration before serving.
var capSliceBytePool uint = 1024

// SetSliceBytePoolCapacity sets the initial capacity of the pooled path buffers. Call
// it during start-up, before any copy or marshal operation; buffers already in the
// pool keep their previous capacity.
func SetSliceBytePoolCapacity(capacity uint) {
	capSliceBytePool = capacity
}

var sliceBytePool = sync.Pool{
	New: func() interface{} {
		return make([]byte, 0, capSliceBytePool)
	},
}

func getSliceByte() []byte {
	return sliceBytePool.Get().([]byte)
}

func putSliceByte(slice []byte) {
	sliceBytePool.Put(slice[:0])
}

var (
	// errNotSet is returned for a right path to something the message does not hold.
	errNotSet = errors.New("field is not set")

	errNotIndex = errors.New("not an index")
)

// splitPath appends the segments of path to parts, the same ones bytes.Split returns.
func splitPath(parts [][]byte, path []byte) [][]byte {
	for {
		i := bytes.IndexByte(path, '.')
		if i < 0 {
			return append(parts, path)
		}
		parts = append(parts, path[:i])
		path = path[i+1:]
	}
}

// parseIndex is strconv.Atoi without its allocated error when part is a field name.
func parseIndex(part []byte) (int, error) {
	if len(part) == 0 || part[0] > '9' {
		return 0, errNotIndex
	}
	return strconv.Atoi(unsafe.String(unsafe.SliceData(part), len(part)))
}

var FieldsMasksZero *FieldsLimiter

// FieldsMask is an interface that controls which fields are included during JSON marshaling.
// Parameters:
// - path: A path string identifying the field, e.g., "BidRequest.Device.Ip".
//         The format follows the structure: "{StructName}.{FieldName}" or nested paths.
// The In method should return true if the field should be included in the output;
// if false, the field will be omitted from the JSON.
type FieldsMask interface {
	In(path string) bool
}

type FieldsLimiter struct {
	Fields map[string]struct{}
}

func (m *FieldsLimiter) In(path string) bool {
	if m == nil {
		return true
	}

	_, ok := m.Fields[path]
	return ok
}

type FieldsScanner struct {
	Fields map[string]struct{}
}

func (m *FieldsScanner) In(path string) bool {
	if m.Fields == nil {
		m.Fields = make(map[string]struct{})
	}
	m.Fields[path] = struct{}{}
	return true
}
`

var getTypeMapMethodTemplate = `func GetType(path string) reflect.Type {
	return fieldTypeMap[path]
}
`

const oneofVariantsDoc = `// OneofVariants lists, for every message field that holds a oneof, the concrete
// wrappers it can contain. The key is "Message.Field", e.g.
// "BidRequest.DistributionchannelOneof".
//
// A oneof is an interface field, and its implementors cannot be enumerated at run
// time because the interface is unexported. A walk over the schema therefore stops
// at a oneof unless it fills the field first, which is what this table is for.
`

var oneofVariantsTemplate = oneofVariantsDoc + `var OneofVariants = map[string][]func() any{
%s
}
`

var oneofVariantsEmptyTemplate = oneofVariantsDoc + `var OneofVariants = map[string][]func() any{}
`
