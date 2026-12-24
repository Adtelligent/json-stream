package fixture

import (
	"bytes"
	"testing"
	"unsafe"

	structpb "github.com/golang/protobuf/ptypes/struct"
)

type overlayFunc func(path string) (OverlayAction, unsafe.Pointer)

func (overlayFunc) Touched(int, []byte) bool { return true }
func (f overlayFunc) Lookup(_ int, path []byte) (OverlayAction, unsafe.Pointer) {
	return f(string(path))
}

func TestOverlayCollections(t *testing.T) {
	newHolder := func(id string) *Holder {
		return &Holder{
			ItemByUint32: map[uint32]*Item{1: {Id: id}},
			ItemByFlag:   map[bool]*Item{true: {Id: "flag"}},
			NameByFlag:   map[bool]string{true: "n"},
			Values:       []*structpb.Value{nil, {Kind: &structpb.Value_StringValue{StringValue: "s"}}},
		}
	}
	want, err := newHolder("new").MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}

	id := "new"
	var got bytes.Buffer
	newHolder("old").WriteJSONWithOverlay(&got, overlayFunc(func(path string) (OverlayAction, unsafe.Pointer) {
		if path == "Holder.ItemByUint32.Id" {
			return OverlaySet, unsafe.Pointer(&id)
		}
		return OverlayKeep, nil
	}))
	if got.String() != string(want) {
		t.Errorf("got %s, want %s", &got, want)
	}
}
