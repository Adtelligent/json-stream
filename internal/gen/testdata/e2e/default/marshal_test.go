package fixture

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestMarshalThenUnmarshalGivesTheSameRequest(t *testing.T) {
	data, err := filledRequest().MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	if !json.Valid(data) {
		t.Fatalf("MarshalJSON wrote invalid JSON: %s", data)
	}

	var got Request
	if err := UnmarshalJson(data, &got); err != nil {
		t.Fatalf("UnmarshalJson: %v\n%s", err, data)
	}
	requireSameRequest(t, &got, filledRequest())
}

func TestMarshalWaysAgree(t *testing.T) {
	r := filledRequest()
	all, err := r.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	masked, err := r.MarshalJSONWithMask(FieldsMasksZero)
	if err != nil {
		t.Fatal(err)
	}
	var written bytes.Buffer
	r.WriteJSONTo(&written, FieldsMasksZero)

	if !bytes.Equal(all, masked) || !bytes.Equal(all, written.Bytes()) {
		t.Errorf("the three ways to marshal disagree:\nMarshalJSON         %s\nMarshalJSONWithMask %s\nWriteJSONTo         %s", all, masked, written.Bytes())
	}
}
