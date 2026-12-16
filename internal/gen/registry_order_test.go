package gen

import (
	"slices"
	"strings"
	"testing"
)

func TestRegistryStructNamesAreAlphabetical(t *testing.T) {
	reg, err := buildRegistryFromAST(loadFixture(t, "fixture.src.go"))
	if err != nil {
		t.Fatalf("buildRegistryFromAST: %v", err)
	}

	want := []string{"App", "Device", "Geo", "Imp", "Publisher", "Request", "Request_App", "Request_Site", "Segment", "Site"}
	assertOrder(t, "struct names", want, slices.Collect(reg.structNames()))
}

func TestRegistryImplementorsAreAlphabetical(t *testing.T) {
	reg, err := buildRegistryFromAST(loadFixture(t, orderFixture))
	if err != nil {
		t.Fatalf("buildRegistryFromAST: %v", err)
	}

	want := []string{"Order_Kiosk", "Order_Shop"}
	assertOrder(t, "implementors", want, wrappersOf(reg.oneofOf("isOrder_ChannelOneof")))
}

func assertOrder(t *testing.T, what string, want, got []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: got %v, want %v", what, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s: got %v, want %v", what, got, want)
		}
	}
}

func TestAccessorsWalkTheSameOrderEveryTime(t *testing.T) {
	reg, err := buildRegistryFromAST(loadFixture(t, "fixture.src.go"))
	if err != nil {
		t.Fatalf("buildRegistryFromAST: %v", err)
	}

	const iface = "isRequest_DistributionchannelOneof"
	structs := slices.Collect(reg.structNames())
	implementors := wrappersOf(reg.oneofOf(iface))

	assertOrder(t, "struct names on a second walk", structs, slices.Collect(reg.structNames()))
	assertOrder(t, "implementors on a second walk", implementors, wrappersOf(reg.oneofOf(iface)))
}

func wrappersOf(o oneofInfo) []string {
	var names []string
	for _, v := range o.variantsInOrder() {
		names = append(names, v.wrapper)
	}
	return names
}

func TestImplementorsDeduplicatesRepeatedMarkerMethodDeclarations(t *testing.T) {
	src := []byte(`package p

type isRequest_Oneof interface{ isRequest_Oneof() }

type Request struct {
	Oneof isRequest_Oneof ` + "`" + `protobuf_oneof:"oneof"` + "`" + `
}

type Request_Site struct{ Site *Site }
type Request_App struct{ App *App }
type Site struct{ Id string }
type App struct{ Id string }

func (*Request_Site) isRequest_Oneof() {}
func (*Request_App) isRequest_Oneof()  {}
func (*Request_Site) isRequest_Oneof() {}
`)

	reg, err := buildRegistryFromAST(src)
	if err != nil {
		t.Fatalf("buildRegistryFromAST: %v", err)
	}

	want := []string{"Request_App", "Request_Site"}
	assertOrder(t, "implementors of a twice-declared marker method", want, wrappersOf(reg.oneofOf("isRequest_Oneof")))
}

func TestStructDeclaredInTwoGluedFilesIsGeneratedOnce(t *testing.T) {
	src := []byte(`package p

type Site struct{ Id string }
type App struct{ Id string }
type Site struct{ Id string }
`)

	out, err := Generate(src, Options{HasCopyFunctions: true})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	for _, c := range []struct {
		file, content, decl string
	}{
		{"structure", string(out.Structure), "func (src *Site) Copy() *Site {"},
		{"structure", string(out.Structure), `"Site.Id": reflect.TypeOf(Site{}.Id),`},
		{"qtpl", string(out.QTPL), "{% func siteJSON(d *Site, mask FieldsMask) %}"},
	} {
		if n := strings.Count(c.content, c.decl); n != 1 {
			t.Errorf("%s file declares %q %d times, want once", c.file, c.decl, n)
		}
	}
}
