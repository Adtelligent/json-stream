package fixture

import (
	"strings"
	"testing"
)

func TestRawStringFieldIsWrittenWithoutEscaping(t *testing.T) {
	r := &Request{Id: "req-1", Imp: []*Imp{{Id: "imp-1", Adm: `<ad src=\"x\">`}}}
	data, err := r.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"id":"imp-1","adm":"<ad src=\"x\">"}`; !strings.Contains(string(data), want) {
		t.Fatalf("got %s\nwant it to contain %s", data, want)
	}

	var got Request
	if err := UnmarshalJson(data, &got); err != nil {
		t.Fatalf("UnmarshalJson: %v\n%s", err, data)
	}
	if want := `<ad src="x">`; got.Imp[0].Adm != want {
		t.Errorf("read back Adm %q, want %q", got.Imp[0].Adm, want)
	}
}
