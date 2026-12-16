package gen

import (
	"go/format"
	"strings"
	"testing"
)

func generateCase(t *testing.T, name string) Output {
	t.Helper()
	c := goldenCaseByName(t, name)
	out, err := Generate(c.source(t), c.options(t))
	if err != nil {
		t.Fatalf("case %s: Generate: %v", name, err)
	}
	return out
}

func TestGeneratedGoFilesPassGoFormat(t *testing.T) {
	for _, c := range goldenCases {
		t.Run(c.name, func(t *testing.T) {
			for _, file := range goFilesOf(generateCase(t, c.name)) {
				if _, err := format.Source(file.content); err != nil {
					t.Errorf("generated %s does not parse: %v", file.name, err)
				}
			}
		})
	}
}

// TestOneofIsAddressable covers the shapes a oneof needs the generator to emit, all
// of which were missing: its members have no entry in the type map, the copy hands
// the redefiner an interface instead of the member's own type, and a schema walk
// cannot enumerate the variants at run time.
func TestOneofIsAddressable(t *testing.T) {
	// gofmt aligns map literals, so the number of spaces between a key and its value
	// depends on the longest key in the block. Compare on collapsed whitespace.
	structures := collapseSpaces(string(generateCase(t, "order_bool_to_int").Structure))

	for _, want := range []string{
		// Both members registered under the type of the wrapper's inner field.
		`"Order.Shop": reflect.TypeOf(Order_Shop{}.Shop)`,
		`"Order.Kiosk": reflect.TypeOf(Order_Kiosk{}.Kiosk)`,
		// The redefiner is handed the new wrapper's field, not the oneof interface.
		`unsafe.Pointer(&w0.Kiosk)`,
		// Set and Drop are distinguishable.
		"case RedefineSet:",
		// The variants are written down for schema walks.
		`"Order.ChannelOneof": {`,
		`func() any { return &Order_Shop{} }`,
	} {
		if !strings.Contains(structures, want) {
			t.Errorf("generated structures do not contain %q", want)
		}
	}
}

// TestNoGlobalStateInGeneratedCode covers the two process-wide side effects a
// generated library must not have: a flag in the global flag set, and a jsoniter
// customisation on the shared config.
func TestNoGlobalStateInGeneratedCode(t *testing.T) {
	for _, c := range goldenCases {
		t.Run(c.name, func(t *testing.T) {
			out := generateCase(t, c.name)
			for _, file := range goFilesOf(out) {
				// The generated code explains in comments what it no longer does, so the
				// check has to look at code only.
				src := stripComments(string(file.content))
				for _, forbidden := range []string{
					`flag.Uint(`,
					`flag.Bool(`,
					`flag.String(`,
					`jsoniter.RegisterTypeDecoder(`,
					`jsoniter.ConfigCompatibleWithStandardLibrary`,
				} {
					if strings.Contains(src, forbidden) {
						t.Errorf("%s contains %q, which mutates process-wide state", file.name, forbidden)
					}
				}
			}
		})
	}
}

// TestByteLiteralsAreHoisted covers the allocation that dominated every copy.
//
// []byte("Field") allocates unless the compiler can prove the slice does not outlive
// the call, and these are passed to an interface method, which it cannot see through.
// One heap allocation per field per copy: 87% of what a copy allocated for the
// OpenRTB model. Converting once at init removes them.
func TestByteLiteralsAreHoisted(t *testing.T) {
	structures := string(generateCase(t, "order_bool_to_int").Structure)

	// The declarations block is where the conversions are supposed to live; every
	// occurrence before it is one that still happens on each call.
	const declsMarker = "// Field names and path segments, converted once"
	body, _, found := strings.Cut(structures, declsMarker)
	if !found {
		t.Fatal("the hoisted declarations block is missing")
	}
	if n := strings.Count(stripComments(body), `[]byte("`); n != 0 {
		t.Errorf("%d []byte(...) conversions remain outside the declarations block; each is a heap allocation per call", n)
	}
	for _, want := range []string{
		"var (\n\tbyteLitDot ",                  // the declarations block
		"byteLitDotItems  = []byte(\".Items\")", // a path segment
		"wildcardPath, byteLitId,",              // used at a Redefine call site
	} {
		if !strings.Contains(collapseSpaces(structures), collapseSpaces(want)) {
			t.Errorf("generated structures do not contain %q", want)
		}
	}
}

// TestShortPathIsRejected covers the resolver prologue, which used to index parts[1]
// after checking only that the path was non-empty.
func TestShortPathIsRejected(t *testing.T) {
	structures := string(generateCase(t, "order_bool_to_int").Structure)
	if !strings.Contains(structures, "if len(parts) < 2 {") {
		t.Error("GetValueUnsafePointer does not guard against a path with no field segment")
	}
}

// collapseSpaces reduces every run of spaces and tabs to a single space, so an
// assertion about generated code does not depend on gofmt's alignment.
func collapseSpaces(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	space := false
	for _, r := range src {
		if r == ' ' || r == '\t' {
			space = true
			continue
		}
		if space {
			if r != '\n' {
				b.WriteByte(' ')
			}
			space = false
		}
		b.WriteRune(r)
	}
	return b.String()
}

// stripComments drops whole-line // comments, so a test asserting that some
// construct is absent is not fooled by a comment explaining its absence.
func stripComments(src string) string {
	var kept []string
	for _, line := range strings.Split(src, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "//") {
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}
