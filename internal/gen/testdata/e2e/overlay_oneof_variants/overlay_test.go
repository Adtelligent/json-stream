package fixture

import (
	"bytes"
	"testing"
	"unsafe"
)

type overlayFunc func(path string) (OverlayAction, unsafe.Pointer)

func (overlayFunc) Touched(int, []byte) bool { return true }
func (f overlayFunc) Lookup(_ int, path []byte) (OverlayAction, unsafe.Pointer) {
	return f(string(path))
}

func TestOverlayOneofVariants(t *testing.T) {
	num, id := int32(0), "new"
	overlay := overlayFunc(func(path string) (OverlayAction, unsafe.Pointer) {
		switch path {
		case "Holder.Num":
			return OverlaySet, unsafe.Pointer(&num)
		case "Holder.Ref.Id":
			return OverlaySet, unsafe.Pointer(&id)
		}
		return OverlayKeep, nil
	})
	dropMember := overlayFunc(func(path string) (OverlayAction, unsafe.Pointer) {
		if path == "Holder.Num" || path == "Holder.Ref" {
			return OverlayDrop, nil
		}
		return OverlayKeep, nil
	})

	for _, tc := range []struct {
		name       string
		kind, want isHolder_Kind
		overlay    Overlay
	}{
		{"none", nil, nil, overlay},
		{"empty", &Holder_Empty{}, &Holder_Empty{}, overlay},
		{"without a name", &Holder_Raw{Raw: "r"}, &Holder_Raw{Raw: "r"}, overlay},
		{"set to zero", &Holder_Num{Num: 5}, &Holder_Num{}, overlay},
		{"set inside", &Holder_Ref{Ref: &Ref{Id: "old"}}, &Holder_Ref{Ref: &Ref{Id: "new"}}, overlay},
		{"absent message", &Holder_Ref{}, &Holder_Ref{}, overlay},
		{"drop a number", &Holder_Num{Num: 5}, nil, dropMember},
		{"drop a message", &Holder_Ref{Ref: &Ref{Id: "old"}}, nil, dropMember},
	} {
		want, err := (&Holder{Name: "n", Kind: tc.want, Tail: 1}).MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		var got bytes.Buffer
		(&Holder{Name: "n", Kind: tc.kind, Tail: 1}).WriteJSONWithOverlay(&got, tc.overlay)
		if got.String() != string(want) {
			t.Errorf("%s: got %s, want %s", tc.name, &got, want)
		}
	}
}
