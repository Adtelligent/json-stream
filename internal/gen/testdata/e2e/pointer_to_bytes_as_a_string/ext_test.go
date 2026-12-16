package fixture

import (
	"bytes"
	"testing"
)

func TestPointerToBytesIsWrittenAsAString(t *testing.T) {
	ext := []byte(`{"a":1}`)
	data, err := (&Holder{Ext: &ext}).MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"ext":"{\"a\":1}"}`; string(data) != want {
		t.Errorf("got %s, want %s", data, want)
	}
}

func TestPointerToBytesWrittenAsAStringIsReadBack(t *testing.T) {
	ext := []byte(`{"a":1}`)
	data, err := (&Holder{Ext: &ext}).MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}

	var got Holder
	if err := UnmarshalJson(data, &got); err != nil {
		t.Fatalf("UnmarshalJson: %v\n%s", err, data)
	}
	if got.Ext == nil || !bytes.Equal(*got.Ext, ext) {
		t.Errorf("read back %v, want %q", got.Ext, ext)
	}
}

func TestAnEmptyStringIsReadAsAPointerToEmptyBytes(t *testing.T) {
	var got Holder
	if err := UnmarshalJson([]byte(`{"ext":""}`), &got); err != nil {
		t.Fatal(err)
	}
	if got.Ext == nil || *got.Ext == nil || len(*got.Ext) != 0 {
		t.Errorf("read back %#v; want a pointer to empty bytes that are not nil", got.Ext)
	}
}

func TestPointersToBytesReadBackShareNoMemory(t *testing.T) {
	for _, c := range []struct{ json, want string }{
		{`"x"`, "x"},
		{`"xy"`, "xy"},
	} {
		t.Run(c.want, func(t *testing.T) {
			data := []byte(`{"ext":` + c.json + `}`)
			var first, second Holder
			if err := UnmarshalJson(data, &first); err != nil {
				t.Fatal(err)
			}
			if err := UnmarshalJson(data, &second); err != nil {
				t.Fatal(err)
			}
			(*first.Ext)[0] = '#'
			if string(*second.Ext) != c.want {
				t.Errorf("changing one value read back changed another to %q; want %q", *second.Ext, c.want)
			}
		})
	}
}
