package gen

import (
	"reflect"
	"testing"
)

func TestTwoQTPLFileCallsInARowGiveTheSameResult(t *testing.T) {
	for _, c := range goldenCases {
		t.Run(c.name, func(t *testing.T) {
			f, err := newSrcFile(c.source(t), c.options(t))
			if err != nil {
				t.Fatalf("newSrcFile: %v", err)
			}
			afterInit := *f

			first, err := f.qtplFile()
			if err != nil {
				t.Fatalf("first qtplFile: %v", err)
			}
			if !reflect.DeepEqual(afterInit, *f) {
				before, after := afterInit, *f
				before.content, after.content = nil, nil
				t.Fatalf("qtplFile changed the srcFile init() left\nafter init:     %+v\nafter qtplFile: %+v", before, after)
			}

			second, err := f.qtplFile()
			if err != nil {
				t.Fatalf("second qtplFile: %v", err)
			}
			if first != second {
				t.Errorf("the second qtplFile differs from the first\n%s", firstDiff(first, second))
			}
		})
	}
}

func TestQTPLWritesStructpbUnderAnyImportAlias(t *testing.T) {
	const src = `package fixture

import (
	pbstruct "google.golang.org/protobuf/types/known/structpb"
)

type Holder struct {
	S *pbstruct.Struct ` + "`" + `protobuf:"bytes,1,opt,name=s,proto3" json:"s,omitempty"` + "`" + `
	V *pbstruct.Value  ` + "`" + `protobuf:"bytes,2,opt,name=v,proto3" json:"v,omitempty"` + "`" + `
}
`
	out, err := Generate([]byte(src), Options{HasCopyFunctions: true})
	if err != nil {
		t.Fatalf("Generate rejected structpb imported as pbstruct: %v", err)
	}

	qtpl := string(out.QTPL)
	assertContains(t, qtpl, "extB, err := d.S.MarshalJSON()", "Holder.S written by structpb's own marshaler")
	assertContains(t, qtpl, "extB, err := d.V.MarshalJSON()", "Holder.V written by structpb's own marshaler")
}

func TestQTPLGuardsAStructHeldByValueWithTheMaskOnly(t *testing.T) {
	out, err := Generate(loadFixture(t, goldenFixture), Options{HasCopyFunctions: true})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	qtpl := string(out.QTPL)
	assertContains(t, qtpl, `{% if mask.In("Site.Publisher") %}`, "Site.Publisher guarded by the mask")
	assertNotContains(t, qtpl, `&d.Publisher != nil`, "Site.Publisher guarded by an address check that is always true")
}
