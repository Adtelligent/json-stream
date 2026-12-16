package gen

import (
	"fmt"
	"strings"
	"testing"
)

func structpbHolderSource(importLine, alias string) []byte {
	return fmt.Appendf(nil, `package fixture

import (
	%[1]s
)

type Holder struct {
	Doc   *%[2]s.Struct `+"`json:\"doc,omitempty\"`"+`
	Value *%[2]s.Value  `+"`json:\"value,omitempty\"`"+`
}
`, importLine, alias)
}

func structureFileFor(t *testing.T, src []byte) string {
	t.Helper()
	f, err := newSrcFile(src, Options{HasCopyFunctions: true})
	if err != nil {
		t.Fatalf("newSrcFile: %v", err)
	}
	structure, err := f.structureFile()
	if err != nil {
		t.Fatalf("structureFile: %v", err)
	}
	return structure
}

func TestCopyFilterAndGetValueTreatStructpbAliasLikeStructpb(t *testing.T) {
	want := structureFileFor(t, structpbHolderSource(`structpb "github.com/golang/protobuf/ptypes/struct"`, "structpb"))
	for _, snippet := range []string{
		"dst.Doc = proto.Clone(src.Doc).(*structpb.Struct)",
		"dst.Value = proto.Clone(src.Value).(*structpb.Value)",
		"filterStructpbStruct(obj.Doc, modifier",
		"// Value - simple field",
	} {
		if !strings.Contains(want, snippet) {
			t.Fatalf("structure file for the structpb alias lacks %q", snippet)
		}
	}
	for _, descent := range []string{"obj.Doc.getValueUnsafePointer", "obj.Value.getValueUnsafePointer"} {
		if strings.Contains(want, descent) {
			t.Fatalf("GetValueUnsafePointer descends into a structpb field: %q", descent)
		}
	}

	for _, importLine := range []string{
		`pbstruct "google.golang.org/protobuf/types/known/structpb"`,
		`pbstruct "github.com/golang/protobuf/ptypes/struct"`,
	} {
		t.Run(importLine, func(t *testing.T) {
			got := structureFileFor(t, structpbHolderSource(importLine, "pbstruct"))
			if got == want {
				return
			}
			gotLines, wantLines := strings.Split(got, "\n"), strings.Split(want, "\n")
			for i := range min(len(gotLines), len(wantLines)) {
				if gotLines[i] != wantLines[i] {
					t.Fatalf("structure file differs from the structpb alias at line %d:\ngot:  %s\nwant: %s", i+1, gotLines[i], wantLines[i])
				}
			}
			t.Fatalf("structure file differs from the structpb alias in length: %d lines, want %d", len(gotLines), len(wantLines))
		})
	}
}
