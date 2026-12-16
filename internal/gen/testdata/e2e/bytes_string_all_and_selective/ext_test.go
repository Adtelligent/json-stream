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
