package fixture

import (
	"bytes"
	"testing"
)

func TestBytesAreWrittenAsAStringUnderTheCamelCaseName(t *testing.T) {
	data, err := (&Holder{ExtData: []byte(`{"a":1}`)}).MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"extData":"{\"a\":1}"}`; string(data) != want {
		t.Errorf("got %s, want %s", data, want)
	}
}

func TestBytesWrittenAsAStringUnderTheCamelCaseNameAreReadBack(t *testing.T) {
	want := []byte(`{"a":1}`)
	data, err := (&Holder{ExtData: want}).MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}

	var got Holder
	if err := UnmarshalJson(data, &got); err != nil {
		t.Fatalf("UnmarshalJson: %v\n%s", err, data)
	}
	if !bytes.Equal(got.ExtData, want) {
		t.Errorf("read back %q from %s, want %q", got.ExtData, data, want)
	}
}
