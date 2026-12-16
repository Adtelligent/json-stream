package gen

import (
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"
)

// disk.
type stubPolicy struct {
	required map[string]struct{}
	modes    map[string]renderMode
}

func (p stubPolicy) isRequired(class, field string) bool {
	_, ok := p.required[class+"."+field]
	return ok
}

func (p stubPolicy) render(class, field string) renderMode {
	return p.modes[class+"."+field]
}

func TestGenerateHonoursSuppliedFieldPolicy(t *testing.T) {
	policy := stubPolicy{
		required: map[string]struct{}{"Imp.Bidfloor": {}},
		modes: map[string]renderMode{
			"Imp.Adm": renderRaw,
			"Imp.Ext": renderBytesAsString,
		},
	}

	out, err := Generate(loadFixture(t, goldenFixture), Options{HasCopyFunctions: true, Policy: policy})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	qtpl := string(out.QTPL)
	assertContains(t, qtpl, `"{%s= d.Adm %}"`, "raw string field Imp.Adm")
	assertContains(t, qtpl, `{%q= unsafe.String(unsafe.SliceData(d.Ext), len(d.Ext)) %}`, "[]byte field Imp.Ext as a JSON string")
	assertContains(t, qtpl, `"unsafe"`, "unsafe import required by Imp.Ext")
	assertContains(t, qtpl, `{%f= float64(d.Bidfloor) %}`, "required field Imp.Bidfloor")
	assertNotContains(t, qtpl, `mask.In("Imp.Bidfloor")`, "required field Imp.Bidfloor is emitted without an empty check")
	assertContains(t, string(out.Unmarshal), `structDescriptor.Type.String() == "fixture.Imp"`, "byte string decoder binding for Imp.Ext")
}

func TestGenerateIgnoresBytesModeOnAStringField(t *testing.T) {
	policy := stubPolicy{modes: map[string]renderMode{"Imp.Id": renderBytesAsString}}

	out, err := Generate(loadFixture(t, goldenFixture), Options{HasCopyFunctions: true, Policy: policy})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	qtpl := string(out.QTPL)
	assertContains(t, qtpl, `{%q= d.Id %}`, "string field Imp.Id stays escaped")
	assertNotContains(t, qtpl, `unsafe.SliceData(d.Id)`, "string field Imp.Id is not rendered as raw bytes")
}

func TestGenerateReturnsErrorWhenAByteFieldIsAskedToRenderRaw(t *testing.T) {
	policy := stubPolicy{modes: map[string]renderMode{"Imp.Ext": renderRaw}}

	_, err := Generate(loadFixture(t, goldenFixture), Options{HasCopyFunctions: true, Policy: policy})
	if err == nil {
		t.Fatal("Generate accepted a []byte field asked to render as a raw string; want an error")
	}
	for _, want := range []string{"Imp.Ext", "raw string"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error does not mention %q: %v", want, err)
		}
	}
}

func TestGenerateReturnsErrorWhenAUint8SliceFieldIsAskedToRenderRaw(t *testing.T) {
	policy := stubPolicy{modes: map[string]renderMode{"Holder.Ext": renderRaw}}

	for _, fixture := range []string{"bytes_string_uint8.src.go", "bytes_string_uint8_ptr.src.go"} {
		t.Run(fixture, func(t *testing.T) {
			_, err := Generate(loadFixture(t, fixture), Options{HasCopyFunctions: true, Policy: policy})
			if err == nil {
				t.Fatal("Generate accepted a []uint8 field asked to render as a raw string; want an error")
			}
			for _, want := range []string{"Holder.Ext", "raw string"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error does not mention %q: %v", want, err)
				}
			}
		})
	}
}

func TestNilPolicyRequiresNothingAndEscapesEverything(t *testing.T) {
	src := loadFixture(t, goldenFixture)

	withoutPolicy, err := Generate(src, Options{HasCopyFunctions: true})
	if err != nil {
		t.Fatalf("Generate without a policy: %v", err)
	}
	withEmptyPolicy, err := Generate(src, Options{HasCopyFunctions: true, Policy: stubPolicy{}})
	if err != nil {
		t.Fatalf("Generate with an empty policy: %v", err)
	}

	for i, file := range goldenFiles(withoutPolicy) {
		want := string(goldenFiles(withEmptyPolicy)[i].content)
		if want == string(file.content) {
			continue
		}
		t.Errorf("%s: a nil policy differs from a policy that requires nothing and escapes everything\n%s",
			file.name, firstDiff(want, string(file.content)))
	}
}

func TestFieldPolicyGlobalSwitchOverridesSelectiveConfig(t *testing.T) {
	policy := NewFieldPolicy(FieldSettings{
		BytesAsStrings:      map[string][]string{"Imp": {"Ext"}},
		IsAllBytesAsStrings: true,
	})

	if got := policy.render("Device", "Ext"); got != renderBytesAsString {
		t.Errorf("field outside the selective config: got %v, want %v", got, renderBytesAsString)
	}
	if got := policy.render("Imp", "Ext"); got != renderBytesAsString {
		t.Errorf("field inside the selective config: got %v, want %v", got, renderBytesAsString)
	}
}

func TestFieldPolicyReadsTheThreeConfigs(t *testing.T) {
	policy := NewFieldPolicy(FieldSettings{
		Required:       map[string][]string{"Request": {"Test", "Tmax"}},
		RawStrings:     map[string][]string{"Imp": {"Adm"}},
		BytesAsStrings: map[string][]string{"Imp": {"Ext"}},
	})

	if !policy.isRequired("Request", "Tmax") {
		t.Error("Request.Tmax is in the required config but the policy does not require it")
	}
	if policy.isRequired("Request", "Id") {
		t.Error("Request.Id is not in the required config but the policy requires it")
	}
	if got := policy.render("Imp", "Adm"); got != renderRaw {
		t.Errorf("Imp.Adm: got %v, want %v", got, renderRaw)
	}
	if got := policy.render("Imp", "Ext"); got != renderBytesAsString {
		t.Errorf("Imp.Ext: got %v, want %v", got, renderBytesAsString)
	}
	if got := policy.render("Imp", "Id"); got != renderEscaped {
		t.Errorf("Imp.Id: got %v, want %v", got, renderEscaped)
	}
}

func TestFieldPolicyDoesNotAliasTheCallersMaps(t *testing.T) {
	settings := FieldSettings{Required: map[string][]string{"Request": {"Test"}}}
	policy := NewFieldPolicy(settings)

	settings.Required["Request"] = append(settings.Required["Request"], "Id")
	delete(settings.Required, "Request")

	if !policy.isRequired("Request", "Test") {
		t.Error("mutating the settings after construction changed the policy")
	}
	if policy.isRequired("Request", "Id") {
		t.Error("mutating the settings after construction added a field to the policy")
	}
}

func TestPackageGenNeverReadsFromDisk(t *testing.T) {
	banned := map[string]string{
		"os":            "package gen takes its source as an argument; reading it here puts the file system behind the seam",
		"io/ioutil":     "package gen takes its source as an argument; reading it here puts the file system behind the seam",
		"path/filepath": "package gen does not name files; that belongs to the caller",
	}

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("list package sources: %v", err)
	}

	fset := token.NewFileSet()
	scanned := 0
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		scanned++

		for _, imp := range file.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			if reason, ok := banned[path]; ok {
				t.Errorf("%s: %s must not be imported by package gen: %s", fset.Position(imp.Pos()), path, reason)
			}
		}
	}

	if scanned == 0 {
		t.Fatal("scanned no package sources; the check would pass vacuously")
	}
}

func assertContains(t *testing.T, haystack, needle, what string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Errorf("generated output has no %s; expected it to contain %q", what, needle)
	}
}

func assertNotContains(t *testing.T, haystack, needle, what string) {
	t.Helper()
	if strings.Contains(haystack, needle) {
		t.Errorf("%s: generated output unexpectedly contains %q", what, needle)
	}
}

func TestGenerateRejectsAByteFieldInTheRawStringConfig(t *testing.T) {
	rawStrings := map[string][]string{"Imp": {"Adm", "Ext"}}
	cases := []struct {
		name     string
		settings FieldSettings
	}{
		{
			name:     "no []byte rule contests the field",
			settings: FieldSettings{RawStrings: rawStrings},
		},
		{
			name:     "the global switch contests the field",
			settings: FieldSettings{RawStrings: rawStrings, IsAllBytesAsStrings: true},
		},
		{
			name:     "the selective config contests the field",
			settings: FieldSettings{RawStrings: rawStrings, BytesAsStrings: map[string][]string{"Imp": {"Ext"}}},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := Generate(loadFixture(t, goldenFixture), Options{
				HasCopyFunctions: true,
				Policy:           NewFieldPolicy(c.settings),
			})
			if err == nil {
				t.Fatal("Generate accepted a []byte field named by the raw string config; want an error")
			}
			for _, want := range []string{"Imp.Ext", "raw string"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error does not mention %q: %v", want, err)
				}
			}
		})
	}
}

func TestGenerateAcceptsRawStringConfigOnNonStringFields(t *testing.T) {
	policy := NewFieldPolicy(FieldSettings{RawStrings: map[string][]string{
		"Imp": {"Bidfloor", "Battr", "Keywords", "Metadata"},
	}})

	out, err := Generate(loadFixture(t, goldenFixture), Options{HasCopyFunctions: true, Policy: policy})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	qtpl := string(out.QTPL)
	assertContains(t, qtpl, `{%f= float64(d.Bidfloor) %}`, "float field Imp.Bidfloor rendered the ordinary way")
	assertNotContains(t, qtpl, `{%s= d.Bidfloor %}`, "float field Imp.Bidfloor is not rendered raw")
}
