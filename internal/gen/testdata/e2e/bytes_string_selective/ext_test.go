package fixture

import (
	"bytes"
	"testing"
)

func requestWithEveryExt() *Request {
	return &Request{
		Id:     "req-1",
		Imp:    []*Imp{{Id: "imp-1", Ext: []byte(`{"a":1}`)}},
		Device: &Device{Ext: []byte{1, 2}},
	}
}

func TestOnlyTheConfiguredExtIsWrittenAsAString(t *testing.T) {
	data, err := requestWithEveryExt().MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":"req-1","test":false,"imp":[{"id":"imp-1","ext":"{\"a\":1}"}],"device":{"ext":[1,2]}}`; string(data) != want {
		t.Errorf("got  %s\nwant %s", data, want)
	}
}

func TestExtLeftAsNumbersIsReadBack(t *testing.T) {
	want := requestWithEveryExt()
	data, err := want.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}

	var got Request
	if err := UnmarshalJson(data, &got); err != nil {
		t.Fatalf("UnmarshalJson: %v\n%s", err, data)
	}
	if !bytes.Equal(got.Device.Ext, want.Device.Ext) {
		t.Errorf("read back Device.Ext %v, want %v", got.Device.Ext, want.Device.Ext)
	}
}

func TestExtWrittenAsAStringIsReadBack(t *testing.T) {
	want := requestWithEveryExt()
	data, err := want.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}

	var got Request
	if err := UnmarshalJson(data, &got); err != nil {
		t.Fatalf("UnmarshalJson: %v\n%s", err, data)
	}
	if !bytes.Equal(got.Imp[0].Ext, want.Imp[0].Ext) {
		t.Errorf("read back Imp.Ext %q, want %q", got.Imp[0].Ext, want.Imp[0].Ext)
	}
}
