package fixture

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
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
	if want := filledHolder(); !reflect.DeepEqual(&got, want) {
		t.Errorf("round trip changed the value:\n got %+v\nwant %+v\njson %s", &got, want, data)
	}
}

func TestLargestUnsignedValuesAreWrittenAsTheyAre(t *testing.T) {
	data, err := (&Holder{Uint: math.MaxUint, Uint64: math.MaxUint64}).MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}

	var got Holder
	if err := UnmarshalJson(data, &got); err != nil {
		t.Fatalf("UnmarshalJson: %v\n%s", err, data)
	}
	if got.Uint != math.MaxUint || got.Uint64 != math.MaxUint64 {
		t.Errorf("read back Uint %d and Uint64 %d from %s; want %d and %d", got.Uint, got.Uint64, data, uint(math.MaxUint), uint64(math.MaxUint64))
	}
}
