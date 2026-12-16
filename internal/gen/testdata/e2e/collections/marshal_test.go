package fixture

import (
	"encoding/json"
	"testing"

	"google.golang.org/protobuf/types/known/structpb"
)

func TestMarshalThenUnmarshalGivesTheSameHolder(t *testing.T) {
	data, err := filledHolder().MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(data) {
		t.Fatalf("MarshalJSON wrote invalid JSON: %s", data)
	}

	var got Holder
	if err := UnmarshalJson(data, &got); err != nil {
		t.Fatalf("UnmarshalJson: %v\n%s", err, data)
	}
	requireSameHolder(t, &got, filledHolder())
	if t.Failed() {
		t.Logf("json %s", data)
	}
}

func TestMarshalWritesANilStructpbElementAsNull(t *testing.T) {
	h := &Holder{
		Values:       []*structpb.Value{nil, structpb.NewNumberValue(1)},
		Structs:      []*structpb.Struct{nil},
		ValueByName:  map[string]*structpb.Value{"a": nil},
		StructByName: map[string]*structpb.Struct{"a": nil},
	}
	data, err := h.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"values":[null,1],"structs":[null],"valuebyname":{"a":null},"structbyname":{"a":null}}`; string(data) != want {
		t.Fatalf("got %s, want %s", data, want)
	}

	var got Holder
	if err := UnmarshalJson(data, &got); err != nil {
		t.Fatalf("UnmarshalJson: %v\n%s", err, data)
	}
	requireSameHolder(t, &got, h)
}
