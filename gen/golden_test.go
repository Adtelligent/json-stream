package gen

import (
	"flag"
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The generator has no way to check its own output short of running it, so these
// tests run it over a fixture that covers every field shape it treats differently
// and compare the result with committed golden files.
//
// Regenerate the goldens after an intentional change:
//
//	go test ./gen -update
//
// and read the diff before committing it — that diff is the review.
var update = flag.Bool("update", false, "rewrite the golden files in testdata")

// generateFixture runs the generator over testdata/input.go.txt with the flags the
// openrtb model is generated with.
func generateFixture(t *testing.T) (structures, unmarshal, qtpl string) {
	t.Helper()

	// The generator reads its configuration from package-level flag variables.
	setForTest(t, boolToInt, true)
	setForTest(t, copyFunctionsFeature, true)

	input, err := os.ReadFile(filepath.Join("testdata", "input.go.txt"))
	if err != nil {
		t.Fatalf("reading fixture: %v", err)
	}

	f, err := NewWithContent(input)
	if err != nil {
		t.Fatalf("NewWithContent: %v", err)
	}

	rawStructures, err := f.GetStructureFile()
	if err != nil {
		t.Fatalf("GetStructureFile: %v", err)
	}
	rawUnmarshal, err := f.GetUnmarshalFile()
	if err != nil {
		t.Fatalf("GetUnmarshalFile: %v", err)
	}
	if qtpl, err = f.GetQTPLFile(); err != nil {
		t.Fatalf("GetQTPLFile: %v", err)
	}

	// The command formats the Go files before writing them, so the goldens are
	// formatted too and show exactly what lands on disk. This also means a template
	// that emits code which does not parse fails here, with the parse error.
	return gofmtOrFail(t, "structures", rawStructures), gofmtOrFail(t, "unmarshalling", rawUnmarshal), qtpl
}

func gofmtOrFail(t *testing.T, name, src string) string {
	t.Helper()
	formatted, err := format.Source([]byte(src))
	if err != nil {
		t.Fatalf("generated %s does not parse: %v", name, err)
	}
	return string(formatted)
}

func setForTest[T any](t *testing.T, p *T, v T) {
	t.Helper()
	old := *p
	*p = v
	t.Cleanup(func() { *p = old })
}

func TestGoldenOutput(t *testing.T) {
	structures, unmarshal, qtpl := generateFixture(t)

	for name, got := range map[string]string{
		"structures.gen.go.golden":    structures,
		"unmarshalling.gen.go.golden": unmarshal,
		"template.gen.qtpl.golden":    qtpl,
	} {
		path := filepath.Join("testdata", name)
		if *update {
			if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
				t.Fatalf("writing %s: %v", name, err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("reading %s (run `go test ./gen -update` to create it): %v", name, err)
		}
		if got != string(want) {
			t.Errorf("%s differs from the golden file; run `go test ./gen -update` and review the diff\n%s",
				name, firstDifference(got, string(want)))
		}
	}
}

// TestOutputIsDeterministic guards against map iteration leaking into the output.
// The generator collects structures and interface implementors from maps; without an
// explicit sort it emitted the same declarations in a different order on every run,
// so every regeneration produced a diff of the whole file and two developers
// regenerating the same input got different results.
func TestOutputIsDeterministic(t *testing.T) {
	const runs = 5

	firstStructures, firstUnmarshal, firstQtpl := generateFixture(t)
	for i := 1; i < runs; i++ {
		structures, unmarshal, qtpl := generateFixture(t)
		if structures != firstStructures {
			t.Fatalf("run %d: structures differ from run 0\n%s", i, firstDifference(structures, firstStructures))
		}
		if unmarshal != firstUnmarshal {
			t.Fatalf("run %d: unmarshalling differs from run 0\n%s", i, firstDifference(unmarshal, firstUnmarshal))
		}
		if qtpl != firstQtpl {
			t.Fatalf("run %d: template differs from run 0\n%s", i, firstDifference(qtpl, firstQtpl))
		}
	}
}

// TestOneofIsAddressable covers the shapes a oneof needs the generator to emit, all
// of which were missing: its members have no entry in the type map, the copy hands
// the redefiner an interface instead of the member's own type, and a schema walk
// cannot enumerate the variants at run time.
func TestOneofIsAddressable(t *testing.T) {
	structures, _, _ := generateFixture(t)
	// gofmt aligns map literals, so the number of spaces between a key and its value
	// depends on the longest key in the block. Compare on collapsed whitespace.
	structures = collapseSpaces(structures)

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
	structures, unmarshal, _ := generateFixture(t)

	for name, src := range map[string]string{"structures": structures, "unmarshalling": unmarshal} {
		// The generated code explains in comments what it no longer does, so the
		// check has to look at code only.
		src = stripComments(src)
		for _, forbidden := range []string{
			`flag.Uint(`,
			`flag.Bool(`,
			`flag.String(`,
			`jsoniter.RegisterTypeDecoder(`,
			`jsoniter.ConfigCompatibleWithStandardLibrary`,
		} {
			if strings.Contains(src, forbidden) {
				t.Errorf("%s contains %q, which mutates process-wide state", name, forbidden)
			}
		}
	}
}

// TestByteLiteralsAreHoisted covers the allocation that dominated every copy.
//
// []byte("Field") allocates unless the compiler can prove the slice does not outlive
// the call, and these are passed to an interface method, which it cannot see through.
// One heap allocation per field per copy: 87% of what a copy allocated for the
// OpenRTB model. Converting once at init removes them.
func TestByteLiteralsAreHoisted(t *testing.T) {
	structures, _, _ := generateFixture(t)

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
	structures, _, _ := generateFixture(t)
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

// firstDifference points at the first line that differs, so a failure names the spot
// instead of dumping two large files.
func firstDifference(got, want string) string {
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < len(gotLines) && i < len(wantLines); i++ {
		if gotLines[i] != wantLines[i] {
			return "first difference at line " + itoa(i+1) + ":\n  got:  " + gotLines[i] + "\n  want: " + wantLines[i]
		}
	}
	if len(gotLines) != len(wantLines) {
		return "files differ in length: got " + itoa(len(gotLines)) + " lines, want " + itoa(len(wantLines))
	}
	return ""
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
