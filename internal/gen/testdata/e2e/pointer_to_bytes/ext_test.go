package fixture

import (
	"bytes"
	"testing"
)

func TestPointerToBytesIsWrittenLikeBytesAndReadBack(t *testing.T) {
	ext := []byte{1, 2}
	data, err := (&Holder{Ext: &ext}).MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"ext":[1,2]}`; string(data) != want {
		t.Fatalf("got %s, want %s: what slice_with_the_switch_off writes for []byte{1, 2}", data, want)
	}

	var got Holder
	if err := UnmarshalJson(data, &got); err != nil {
		t.Fatalf("UnmarshalJson: %v\n%s", err, data)
	}
	if got.Ext == nil || !bytes.Equal(*got.Ext, ext) {
		t.Errorf("read back %v, want %v", got.Ext, ext)
	}
}

func TestNilPointerToBytesIsOmitted(t *testing.T) {
	data, err := (&Holder{}).MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if want := `{}`; string(data) != want {
		t.Errorf("got %s, want %s", data, want)
	}
}
