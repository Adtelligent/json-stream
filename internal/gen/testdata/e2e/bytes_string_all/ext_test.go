package fixture

import (
	"bytes"
	"testing"
)

func requestWithEveryExt() *Request {
	return &Request{
		Id:     "req-1",
		Imp:    []*Imp{{Id: "imp-1", Ext: []byte(`{"a":1}`)}},
		Device: &Device{Ext: []byte("device")},
	}
}

func TestEveryExtIsWrittenAsAString(t *testing.T) {
	data, err := requestWithEveryExt().MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":"req-1","test":false,"imp":[{"id":"imp-1","ext":"{\"a\":1}"}],"device":{"ext":"device"}}`; string(data) != want {
		t.Errorf("got  %s\nwant %s", data, want)
	}
}

func TestEveryExtWrittenAsAStringIsReadBack(t *testing.T) {
	want := requestWithEveryExt()
	data, err := want.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}

	var got Request
	if err := UnmarshalJson(data, &got); err != nil {
		t.Fatalf("UnmarshalJson: %v\n%s", err, data)
	}
	if !bytes.Equal(got.Imp[0].Ext, want.Imp[0].Ext) || !bytes.Equal(got.Device.Ext, want.Device.Ext) {
		t.Errorf("read back Imp.Ext %q and Device.Ext %q; want %q and %q", got.Imp[0].Ext, got.Device.Ext, want.Imp[0].Ext, want.Device.Ext)
	}
}

func TestAnEmptyExtStringIsReadAsEmptyBytes(t *testing.T) {
	var got Request
	if err := UnmarshalJson([]byte(`{"device":{"ext":""}}`), &got); err != nil {
		t.Fatal(err)
	}
	if got.Device.Ext == nil || len(got.Device.Ext) != 0 {
		t.Errorf("read back %#v; want empty bytes that are not nil", got.Device.Ext)
	}
}

func TestExtValuesReadBackShareNoMemory(t *testing.T) {
	for _, c := range []struct{ json, want string }{
		{`"x"`, "x"},
		{`"\n"`, "\n"},
		{`"xy"`, "xy"},
		{`"x\"y"`, `x"y`},
	} {
		t.Run(c.want, func(t *testing.T) {
			data := []byte(`{"device":{"ext":` + c.json + `}}`)
			var first, second Request
			if err := UnmarshalJson(data, &first); err != nil {
				t.Fatal(err)
			}
			if err := UnmarshalJson(data, &second); err != nil {
				t.Fatal(err)
			}
			first.Device.Ext[0] = '#'
			if string(second.Device.Ext) != c.want {
				t.Errorf("changing one value read back changed another to %q; want %q", second.Device.Ext, c.want)
			}
		})
	}
}
