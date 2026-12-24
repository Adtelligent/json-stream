package fixture

import (
	"bytes"
	"testing"
	"unsafe"
)

type dropElements struct{ from int }

func (dropElements) Touched(int, []byte) bool { return true }
func (o dropElements) Lookup(index int, path []byte) (OverlayAction, unsafe.Pointer) {
	if index >= o.from && string(path) == "Imp" {
		return OverlayDrop, nil
	}
	return OverlayKeep, nil
}

func TestRequiredListIsWrittenWhenEveryElementIsDropped(t *testing.T) {
	for keep := range 3 {
		imps := []*Imp{{Id: "a"}, {Id: "b"}}
		want, err := (&Request{Id: "r", Imp: imps[:keep]}).MarshalJSON()
		if err != nil {
			t.Fatal(err)
		}
		var got bytes.Buffer
		(&Request{Id: "r", Imp: imps}).WriteJSONWithOverlay(&got, dropElements{from: keep})
		if got.String() != string(want) {
			t.Errorf("keep %d: got %s, want %s", keep, &got, want)
		}
	}
}
